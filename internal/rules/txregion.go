package rules

import (
	"go/token"
	"go/types"
	"reflect"
	"strconv"
	"sync/atomic"

	"golang.org/x/tools/go/analysis"
	"golang.org/x/tools/go/analysis/passes/buildssa"
	"golang.org/x/tools/go/ssa"
)

// txKind is how a callback-taking call relates to the transaction.
type txKind int

const (
	txOpens txKind = iota + 1
	txJoins
)

// ctxOrigin classifies where a context.Context argument comes from, seen from a transaction callback.
type ctxOrigin int

const (
	ctxNone ctxOrigin = iota
	ctxTx
	ctxDetached
	ctxBackground
	ctxOther
)

var txCallbackSymbols = map[string]txKind{
	"transaction.Transactor.Within":    txOpens,
	"transaction.Manager.Within":       txOpens,
	"transaction.Manager.WithinOrJoin": txJoins,
	"idempotency.DoWithin":             txOpens,
	"idempotency.Guard.ExecuteWithin":  txOpens,
	"inbox.Inbox.Within":               txOpens,
	"inbox.Inbox.JoinTx":               txJoins,
}

// txRegion is the code a transaction callback runs: the callback and every package function and nested callback it reaches.
type txRegion struct {
	Open      ssa.CallInstruction
	Kind      txKind
	Callbacks []*ssa.Function
	Nested    bool
	Calls     []regionCall
	Inner     []regionCall
}

// regionCall is one call reached inside a region, with the origin of its first context argument.
//
// Via is the statement of the callback that reaches the call: the call
// itself when the callback's function or one of its func literals holds it,
// and otherwise the call there that leaves them for the function that does.
type regionCall struct {
	Site   ssa.CallInstruction
	Via    ssa.CallInstruction
	Callee *types.Func
	Ctx    ctxOrigin
}

// txRegions is the per-package result of the transaction-region analysis; Summaries is set on the copy a rule receives.
type txRegions struct {
	SSA       *buildssa.SSA
	Summaries *funcSummaries
	Regions   []*txRegion
	All       []*txRegion
	member    map[ssa.CallInstruction]*txRegion
}

// RegionOf returns the outermost region a call site runs in, or nil outside every transaction.
func (r *txRegions) RegionOf(site ssa.CallInstruction) *txRegion {
	return r.member[site]
}

var regionBuilds atomic.Int64

var txRegionAnalyzer = &analysis.Analyzer{
	Name:       "jimu_txregions",
	Doc:        "Finds transaction callbacks and the package code each one reaches.",
	Requires:   []*analysis.Analyzer{buildssa.Analyzer},
	ResultType: reflect.TypeFor[*txRegions](),
	Run: func(pass *analysis.Pass) (any, error) {
		regionBuilds.Add(1)
		return buildRegions(pass.ResultOf[buildssa.Analyzer].(*buildssa.SSA)), nil
	},
}

func buildRegions(s *buildssa.SSA) *txRegions {
	res := &txRegions{SSA: s, member: map[ssa.CallInstruction]*txRegion{}}
	byOpen := map[ssa.CallInstruction]*txRegion{}
	for _, fn := range s.SrcFuncs {
		eachCall(fn, func(call ssa.CallInstruction) {
			if kind, cbs := txCallbacks(call); kind != 0 && len(cbs) > 0 {
				var fns []*ssa.Function
				for _, cb := range cbs {
					fns = append(fns, cb.Fn)
				}
				r := &txRegion{Open: call, Kind: kind, Callbacks: fns}
				byOpen[call] = r
				res.All = append(res.All, r)
			}
		})
	}
	for _, r := range res.All {
		w := &regionWalker{pkg: s.Pkg, byOpen: byOpen, region: r, seen: map[string]bool{}}
		w.enterCallback(r.Open, nil, nil)
	}
	for _, r := range res.All {
		if r.Nested {
			continue
		}
		res.Regions = append(res.Regions, r)
		for _, c := range r.Calls {
			if res.member[c.Site] == nil {
				res.member[c.Site] = r
			}
		}
	}
	return res
}

type regionWalker struct {
	pkg    *ssa.Package
	byOpen map[ssa.CallInstruction]*txRegion
	region *txRegion
	seen   map[string]bool
}

// regionFrame is where a walk stands: unit is the declared function the callback was written in, and via the call that left it, nil inside it.
type regionFrame struct {
	unit *ssa.Function
	via  ssa.CallInstruction
}

// enter returns the frame of fn when call runs it: a call without a position, as in a method value's wrapper, moves the unit instead of leaving it.
func (f regionFrame) enter(call ssa.CallInstruction, fn *ssa.Function) regionFrame {
	switch {
	case f.via != nil || declaredIn(fn) == f.unit:
		return f
	case !call.Pos().IsValid():
		return regionFrame{unit: declaredIn(fn)}
	}
	return regionFrame{unit: f.unit, via: call}
}

func (f regionFrame) at(call ssa.CallInstruction) ssa.CallInstruction {
	if f.via != nil {
		return f.via
	}
	return call
}

func (w *regionWalker) enterCallback(open ssa.CallInstruction, outer map[ssa.Value]bool, from *regionFrame) {
	_, cbs := txCallbacks(open)
	for _, cb := range cbs {
		tx := map[ssa.Value]bool{}
		if len(cb.Fn.Params) > 0 && isContext(cb.Fn.Params[0].Type()) {
			tx[cb.Fn.Params[0]] = true
		}
		for i, b := range cb.Bindings {
			if i < len(cb.Fn.FreeVars) && outer != nil {
				seedCtx(tx, cb.Fn.FreeVars[i], b, outer)
			}
		}
		frame := regionFrame{unit: declaredIn(cb.Fn)}
		if from != nil {
			frame = from.enter(open, cb.Fn)
		}
		w.walk(cb.Fn, tx, frame)
	}
}

func (w *regionWalker) walk(fn *ssa.Function, tx map[ssa.Value]bool, frame regionFrame) {
	key := fn.String() + "|" + txMask(fn, tx)
	if w.seen[key] {
		return
	}
	w.seen[key] = true
	eachCall(fn, func(call ssa.CallInstruction) {
		common := call.Common()
		reached := regionCall{Site: call, Via: frame.at(call), Callee: calleeFunc(common), Ctx: firstCtx(common, tx)}
		w.region.Calls = append(w.region.Calls, reached)
		if inner, ok := w.byOpen[call]; ok {
			if reached.Ctx == ctxDetached {
				return
			}
			if inner != w.region {
				inner.Nested = true
				if inner.Kind == txOpens {
					w.region.Inner = append(w.region.Inner, reached)
				}
			}
			w.enterCallback(call, tx, &frame)
			return
		}
		if reached.Ctx == ctxTx {
			for _, arg := range common.Args {
				w.walkHanded(call, arg, tx, frame)
			}
		}
		for _, target := range resolveCallTargets(call, w.pkg) {
			callee := target.Fn
			offset := 0
			if common.IsInvoke() && callee.Signature.Recv() != nil {
				offset = 1
			}
			inner := map[ssa.Value]bool{}
			for i, arg := range common.Args {
				if idx := i + offset; idx < len(callee.Params) {
					seedCtx(inner, callee.Params[idx], arg, tx)
				}
			}
			for i, b := range target.Bindings {
				if i < len(callee.FreeVars) {
					seedCtx(inner, callee.FreeVars[i], b, tx)
				}
			}
			w.walk(callee, inner, frame.enter(call, callee))
		}
	})
}

// walkHanded walks the package functions or closures arg names, when they take a context first, as code the transaction runs: a call given the transaction's context runs the callbacks it is handed with it.
func (w *regionWalker) walkHanded(call ssa.CallInstruction, arg ssa.Value, tx map[ssa.Value]bool, frame regionFrame) {
	for _, target := range resolveFuncValues(arg) {
		fn := target.Fn
		if !followsIn(w.pkg, fn) || len(fn.Params) == 0 || fn.Signature.Recv() != nil || !isContext(fn.Params[0].Type()) {
			continue
		}
		inner := map[ssa.Value]bool{fn.Params[0]: true}
		for i, b := range target.Bindings {
			if i < len(fn.FreeVars) {
				seedCtx(inner, fn.FreeVars[i], b, tx)
			}
		}
		w.walk(fn, inner, frame.enter(call, fn))
	}
}

func followsIn(pkg *ssa.Package, fn *ssa.Function) bool {
	if fn.Blocks == nil {
		return false
	}
	if fn.Synthetic != "" {
		return true
	}
	if fn.Origin() != nil {
		fn = fn.Origin()
	}
	return fn.Pkg == pkg
}

func txMask(fn *ssa.Function, tx map[ssa.Value]bool) string {
	out := ""
	for i, p := range fn.Params {
		if on, ok := tx[p]; ok {
			out += strconv.Itoa(i) + ":" + strconv.FormatBool(on) + ","
		}
	}
	for i, fv := range fn.FreeVars {
		if on, ok := tx[fv]; ok {
			out += strconv.Itoa(-1-i) + ":" + strconv.FormatBool(on) + ","
		}
	}
	return out
}

// seedCtx records in inner what the callee's input in receives from arg: true for the transaction's context, false for a context transaction.Detach cut from it.
func seedCtx(inner map[ssa.Value]bool, in, arg ssa.Value, tx map[ssa.Value]bool) {
	switch originOf(arg, tx) {
	case ctxTx:
		inner[in] = true
	case ctxDetached:
		if isContext(arg.Type()) {
			inner[in] = false
		}
	}
}

func txCallbacks(call ssa.CallInstruction) (txKind, []resolvedFunc) {
	common := call.Common()
	callee := calleeFunc(common)
	if callee == nil {
		return 0, nil
	}
	var kind txKind
	for name, k := range txCallbackSymbols {
		if isSymbol(callee, name) {
			kind = k
			break
		}
	}
	if kind == 0 {
		kind = restated(callee)
	}
	if kind == 0 {
		return 0, nil
	}
	for i := len(common.Args) - 1; i >= 0; i-- {
		if sig, ok := common.Args[i].Type().Underlying().(*types.Signature); ok && sig.Params().Len() > 0 && isContext(sig.Params().At(0).Type()) {
			return kind, resolveFuncValues(common.Args[i])
		}
	}
	return kind, nil
}

// restated returns how f relates to the transaction when it is an interface method with the name and signature of transaction.Transactor.Within, inbox.Inbox.Within or inbox.Inbox.JoinTx, and 0 otherwise.
func restated(f *types.Func) txKind {
	sig := f.Signature()
	if sig.Recv() == nil || !types.IsInterface(sig.Recv().Type()) {
		return 0
	}
	switch signatureKey(sig) {
	case transactorSignature:
		if f.Name() == "Within" {
			return txOpens
		}
	case "(context.Context, string, string, func(context.Context) error) (bool, error)":
		switch f.Name() {
		case "Within":
			return txOpens
		case "JoinTx":
			return txJoins
		}
	}
	return 0
}

func funcValue(v ssa.Value) (*ssa.Function, []ssa.Value) {
	switch v := v.(type) {
	case *ssa.Function:
		return v, nil
	case *ssa.MakeClosure:
		fn, _ := v.Fn.(*ssa.Function)
		return fn, v.Bindings
	case *ssa.ChangeType:
		return funcValue(v.X)
	}
	return nil, nil
}

func firstCtx(common *ssa.CallCommon, tx map[ssa.Value]bool) ctxOrigin {
	for _, arg := range common.Args {
		if isContext(arg.Type()) {
			return originOf(arg, tx)
		}
	}
	return ctxNone
}

func originOf(v ssa.Value, tx map[ssa.Value]bool) ctxOrigin {
	if o := (ctxTrace{tx: tx, busy: map[ssa.Value]bool{}}).origin(v); o != ctxNone {
		return o
	}
	return ctxOther
}

// ctxTrace follows a context value back to where it was made: tx maps a value to true when it carries the transaction and to false when transaction.Detach cut it from one; busy holds the values on the current trace, so a value met again through a loop adds ctxNone.
type ctxTrace struct {
	tx   map[ssa.Value]bool
	busy map[ssa.Value]bool
}

func (t ctxTrace) origin(v ssa.Value) ctxOrigin {
	if on, ok := t.tx[v]; ok {
		if on {
			return ctxTx
		}
		return ctxDetached
	}
	if t.busy[v] {
		return ctxNone
	}
	t.busy[v] = true
	defer delete(t.busy, v)
	switch v := v.(type) {
	case *ssa.Call:
		return t.call(&v.Call)
	case *ssa.Extract:
		return t.origin(v.Tuple)
	case *ssa.ChangeInterface:
		return t.origin(v.X)
	case *ssa.MakeInterface:
		return t.origin(v.X)
	case *ssa.ChangeType:
		return t.origin(v.X)
	case *ssa.UnOp:
		if v.Op == token.MUL {
			return t.origin(v.X)
		}
	case *ssa.Alloc:
		return t.stored(v)
	case *ssa.Phi:
		out := ctxNone
		for _, e := range v.Edges {
			out = joinOrigin(out, t.origin(e))
		}
		return out
	}
	return ctxOther
}

func (t ctxTrace) stored(cell *ssa.Alloc) ctxOrigin {
	out := ctxNone
	for _, ref := range *cell.Referrers() {
		if st, ok := ref.(*ssa.Store); ok && st.Addr == cell {
			out = joinOrigin(out, t.origin(st.Val))
		}
	}
	return out
}

func (t ctxTrace) call(common *ssa.CallCommon) ctxOrigin {
	callee := calleeFunc(common)
	if callee != nil && isSymbol(callee, "transaction.Detach") {
		return ctxDetached
	}
	if callee != nil && callee.Pkg() != nil && callee.Pkg().Path() == "context" && (callee.Name() == "Background" || callee.Name() == "TODO") {
		return ctxBackground
	}
	out := ctxOther
	for _, arg := range common.Args {
		if isContext(arg.Type()) {
			switch o := t.origin(arg); o {
			case ctxTx, ctxDetached, ctxBackground:
				return o
			case ctxNone:
				out = ctxNone
			}
		}
	}
	return out
}

func joinOrigin(a, b ctxOrigin) ctxOrigin {
	switch {
	case a == ctxNone:
		return b
	case b == ctxNone || a == b:
		return a
	}
	return ctxOther
}

func eachCall(fn *ssa.Function, visit func(ssa.CallInstruction)) {
	for _, b := range fn.Blocks {
		for _, instr := range b.Instrs {
			if call, ok := instr.(ssa.CallInstruction); ok {
				visit(call)
			}
		}
	}
}

func calleeFunc(common *ssa.CallCommon) *types.Func {
	if common.IsInvoke() {
		return common.Method
	}
	fn := common.StaticCallee()
	if fn == nil {
		return nil
	}
	if fn.Origin() != nil {
		fn = fn.Origin()
	}
	f, _ := fn.Object().(*types.Func)
	return f
}

func isContext(t types.Type) bool {
	n, ok := types.Unalias(t).(*types.Named)
	return ok && n.Obj().Pkg() != nil && n.Obj().Pkg().Path() == "context" && n.Obj().Name() == "Context"
}

// handedTo returns the call that fn, a func literal taking a context first, is passed to where it is made, or nil.
func handedTo(fn *ssa.Function) ssa.CallInstruction {
	if fn == nil || fn.Parent() == nil || len(fn.Params) == 0 || !isContext(fn.Params[0].Type()) {
		return nil
	}
	var out ssa.CallInstruction
	eachCall(fn.Parent(), func(call ssa.CallInstruction) {
		for _, arg := range call.Common().Args {
			if lit, _ := funcValue(arg); lit == fn && out == nil {
				out = call
			}
		}
	})
	return out
}
