package rules

import (
	"go/types"
	"reflect"
	"sort"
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
	Open     ssa.CallInstruction
	Kind     txKind
	Callback *ssa.Function
	Nested   bool
	Calls    []regionCall
}

// regionCall is one call reached inside a region, with the origin of its first context argument.
type regionCall struct {
	Site   ssa.CallInstruction
	Callee *types.Func
	Ctx    ctxOrigin
}

// txRegions is the per-package result of the transaction-region analysis.
type txRegions struct {
	SSA     *buildssa.SSA
	Regions []*txRegion
	All     []*txRegion
	member  map[ssa.CallInstruction]*txRegion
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
			if kind, cb, _ := txCallback(call); kind != 0 && cb != nil {
				r := &txRegion{Open: call, Kind: kind, Callback: cb}
				byOpen[call] = r
				res.All = append(res.All, r)
			}
		})
	}
	for _, r := range res.All {
		w := &regionWalker{pkg: s.Pkg, byOpen: byOpen, region: r, seen: map[string]bool{}}
		w.enterCallback(r.Open, nil)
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

func (w *regionWalker) enterCallback(open ssa.CallInstruction, outer map[ssa.Value]bool) {
	_, cb, bindings := txCallback(open)
	tx := map[ssa.Value]bool{}
	if len(cb.Params) > 0 && isContext(cb.Params[0].Type()) {
		tx[cb.Params[0]] = true
	}
	for i, b := range bindings {
		if i < len(cb.FreeVars) && outer != nil && originOf(b, outer, 0) == ctxTx {
			tx[cb.FreeVars[i]] = true
		}
	}
	w.walk(cb, tx)
}

func (w *regionWalker) walk(fn *ssa.Function, tx map[ssa.Value]bool) {
	key := fn.String() + "|" + txMask(fn, tx)
	if w.seen[key] {
		return
	}
	w.seen[key] = true
	eachCall(fn, func(call ssa.CallInstruction) {
		common := call.Common()
		w.region.Calls = append(w.region.Calls, regionCall{Site: call, Callee: calleeFunc(common), Ctx: firstCtx(common, tx)})
		if inner, ok := w.byOpen[call]; ok {
			if firstCtx(common, tx) == ctxDetached {
				return
			}
			if inner != w.region {
				inner.Nested = true
			}
			w.enterCallback(call, tx)
			return
		}
		callee, bindings := funcValue(common.Value)
		if common.IsInvoke() || callee == nil || !followsIn(w.pkg, callee) {
			return
		}
		inner := map[ssa.Value]bool{}
		for i, arg := range common.Args {
			if i < len(callee.Params) && originOf(arg, tx, 0) == ctxTx {
				inner[callee.Params[i]] = true
			}
		}
		for i, b := range bindings {
			if i < len(callee.FreeVars) && originOf(b, tx, 0) == ctxTx {
				inner[callee.FreeVars[i]] = true
			}
		}
		w.walk(callee, inner)
	})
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
	var idx []int
	for i, p := range fn.Params {
		if tx[p] {
			idx = append(idx, i)
		}
	}
	for i, fv := range fn.FreeVars {
		if tx[fv] {
			idx = append(idx, -1-i)
		}
	}
	sort.Ints(idx)
	out := ""
	for _, i := range idx {
		out += strconv.Itoa(i) + ","
	}
	return out
}

func txCallback(call ssa.CallInstruction) (txKind, *ssa.Function, []ssa.Value) {
	common := call.Common()
	callee := calleeFunc(common)
	if callee == nil {
		return 0, nil, nil
	}
	var kind txKind
	for name, k := range txCallbackSymbols {
		if isSymbol(callee, name) {
			kind = k
			break
		}
	}
	if kind == 0 {
		return 0, nil, nil
	}
	for i := len(common.Args) - 1; i >= 0; i-- {
		if sig, ok := common.Args[i].Type().Underlying().(*types.Signature); ok && sig.Params().Len() > 0 && isContext(sig.Params().At(0).Type()) {
			fn, bindings := funcValue(common.Args[i])
			return kind, fn, bindings
		}
	}
	return kind, nil, nil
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
			return originOf(arg, tx, 0)
		}
	}
	return ctxNone
}

func originOf(v ssa.Value, tx map[ssa.Value]bool, depth int) ctxOrigin {
	if tx[v] {
		return ctxTx
	}
	if depth > 8 {
		return ctxOther
	}
	switch v := v.(type) {
	case *ssa.Call:
		return callOrigin(&v.Call, tx, depth)
	case *ssa.Extract:
		return originOf(v.Tuple, tx, depth+1)
	case *ssa.ChangeInterface:
		return originOf(v.X, tx, depth+1)
	case *ssa.MakeInterface:
		return originOf(v.X, tx, depth+1)
	case *ssa.ChangeType:
		return originOf(v.X, tx, depth+1)
	case *ssa.Phi:
		return phiOrigin(v, tx, depth)
	}
	return ctxOther
}

func callOrigin(common *ssa.CallCommon, tx map[ssa.Value]bool, depth int) ctxOrigin {
	callee := calleeFunc(common)
	if callee != nil && isSymbol(callee, "transaction.Detach") {
		return ctxDetached
	}
	if callee != nil && callee.Pkg() != nil && callee.Pkg().Path() == "context" && (callee.Name() == "Background" || callee.Name() == "TODO") {
		return ctxBackground
	}
	for _, arg := range common.Args {
		if isContext(arg.Type()) {
			if o := originOf(arg, tx, depth+1); o == ctxTx || o == ctxDetached || o == ctxBackground {
				return o
			}
		}
	}
	return ctxOther
}

func phiOrigin(phi *ssa.Phi, tx map[ssa.Value]bool, depth int) ctxOrigin {
	out := ctxNone
	for _, e := range phi.Edges {
		o := originOf(e, tx, depth+1)
		switch {
		case out == ctxNone:
			out = o
		case out != o:
			return ctxOther
		}
	}
	return out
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
