package rules

import (
	"go/types"
	"maps"
	"reflect"
	"strings"
	"sync"

	"golang.org/x/tools/go/analysis"
	"golang.org/x/tools/go/analysis/passes/buildssa"
	"golang.org/x/tools/go/ssa"

	"github.com/go-jimu/jimu/internal/project"
)

// funcSummary is what a function does, as the rules that follow a call into its body would find it.
//
// Saves is the most Repository Saves one execution path runs, 2 standing
// for many. OpensTxParams, TxCtxParams, MutatesParams and RunsEachParams
// hold one bit for each parameter after the receiver: the context a
// transaction opens on, the context a transaction participant gets, the
// value the function changes or saves, and the function value it runs once
// for each of several items.
type funcSummary struct {
	OpensTxParams     uint64 `json:"opens_tx_params,omitempty"`
	JoinsTx           bool   `json:"joins_tx,omitempty"`
	Saves             int    `json:"saves,omitempty"`
	Dispatches        bool   `json:"dispatches,omitempty"`
	MarksDone         bool   `json:"marks_done,omitempty"`
	HasExternalEffect bool   `json:"has_external_effect,omitempty"`
	CallsExternalIO   bool   `json:"calls_external_io,omitempty"`
	RecordsEvents     bool   `json:"records_events,omitempty"`
	DrainsEvents      bool   `json:"drains_events,omitempty"`
	TxCtxParams       uint64 `json:"tx_ctx_params,omitempty"`
	MutatesParams     uint64 `json:"mutates_params,omitempty"`
	RunsEachParams    uint64 `json:"runs_each_params,omitempty"`
}

func (*funcSummary) AFact() {}

func (s funcSummary) isZero() bool {
	return s == (funcSummary{})
}

type funcSummaries struct {
	byFunc map[*types.Func]funcSummary
}

func (fs *funcSummaries) of(f *types.Func) (funcSummary, bool) {
	if fs == nil || f == nil {
		return funcSummary{}, false
	}
	s, ok := fs.byFunc[f.Origin()]
	return s, ok
}

var summaryAnalyzers sync.Map

// funcSummaryAnalyzer returns the analyzer that computes the summaries of a package's functions and exports those of its exported ones as object facts.
func funcSummaryAnalyzer(m *project.Model) *analysis.Analyzer {
	if a, ok := summaryAnalyzers.Load(m); ok {
		return a.(*analysis.Analyzer)
	}
	a, _ := summaryAnalyzers.LoadOrStore(m, &analysis.Analyzer{
		Name:       "jimu_func_summaries",
		Doc:        "Computes and exports compact cross-package behavior summaries for functions and methods.",
		Requires:   []*analysis.Analyzer{buildssa.Analyzer},
		FactTypes:  []analysis.Fact{(*funcSummary)(nil)},
		ResultType: reflect.TypeFor[*funcSummaries](),
		Run: func(pass *analysis.Pass) (any, error) {
			return runFuncSummaries(pass, m), nil
		},
	})
	return a.(*analysis.Analyzer)
}

func summariesOf(pass *analysis.Pass, m *project.Model) *funcSummaries {
	fs, _ := pass.ResultOf[funcSummaryAnalyzer(m)].(*funcSummaries)
	return fs
}

func runFuncSummaries(pass *analysis.Pass, m *project.Model) *funcSummaries {
	out := &funcSummaries{byFunc: map[*types.Func]funcSummary{}}
	s, _ := pass.ResultOf[buildssa.Analyzer].(*buildssa.SSA)
	if role := m.Role(pass.Pkg.Path()); s == nil || isTestSupport(pass.Pkg) || role.Area == project.AreaExternal || role.Area == project.AreaGen {
		return out
	}
	importExternalSummaries(pass, s, out.byFunc)
	b := &summaryBuilder{m: m, pkg: s.Pkg, imported: &funcSummaries{byFunc: maps.Clone(out.byFunc)}, local: map[*ssa.Function]funcSummary{}}
	for changed := true; changed; {
		changed = false
		for _, fn := range s.SrcFuncs {
			if next := b.flags(fn); next != b.local[fn] {
				b.local[fn] = next
				changed = true
			}
		}
	}
	fx := &effects{m: m, pkg: s.Pkg, summaries: b.imported, memo: map[*ssa.Function]bool{}}
	saves := anySave(s, b.imported)
	each := newEachRuns(s.Pkg, b.imported)
	for _, fn := range s.SrcFuncs {
		obj, ok := fn.Object().(*types.Func)
		if !ok || fn.Parent() != nil || strings.HasSuffix(pass.Fset.Position(fn.Pos()).Filename, "_test.go") {
			continue
		}
		sum := b.local[fn]
		if saves {
			sum.Saves = mostSaves(s.Pkg, b.imported, fn)
		}
		sum.HasExternalEffect = fx.holds(fn)
		sum.RunsEachParams = each.Params(fn)
		out.byFunc[obj.Origin()] = sum
		if obj.Exported() && !sum.isZero() {
			pass.ExportObjectFact(obj.Origin(), &sum)
		}
	}
	return out
}

func importExternalSummaries(pass *analysis.Pass, s *buildssa.SSA, dst map[*types.Func]funcSummary) {
	seen := map[*types.Func]bool{}
	for _, fn := range s.SrcFuncs {
		eachCall(fn, func(call ssa.CallInstruction) {
			callee := calleeFunc(call.Common())
			if callee == nil || callee.Pkg() == nil || callee.Pkg() == pass.Pkg {
				return
			}
			orig := callee.Origin()
			if seen[orig] {
				return
			}
			seen[orig] = true
			var sub funcSummary
			if pass.ImportObjectFact(orig, &sub) {
				dst[orig] = sub
			}
		})
	}
}

// savesCounted returns the predicate of the calls that count as one Repository Save on a path: a Save, or a call into another package whose summary saves.
func savesCounted(pkg *types.Package, summaries *funcSummaries) func(ssa.CallInstruction) bool {
	return func(call ssa.CallInstruction) bool {
		if isRepositorySave(call.Common()) {
			return true
		}
		callee := calleeFunc(call.Common())
		if callee == nil || callee.Pkg() == pkg {
			return false
		}
		sub, ok := summaries.of(callee)
		return ok && sub.Saves >= 1
	}
}

// anySave reports whether a function of the package makes a call that counts as a Repository Save.
func anySave(s *buildssa.SSA, imported *funcSummaries) bool {
	counted := savesCounted(s.Pkg.Pkg, imported)
	found := false
	for _, fn := range s.SrcFuncs {
		eachCall(fn, func(call ssa.CallInstruction) { found = found || counted(call) })
	}
	return found
}

// mostSaves returns the most Repository Saves one path through fn runs, transaction callbacks and same-package functions included: 0, 1, or 2 for many.
func mostSaves(pkg *ssa.Package, imported *funcSummaries, fn *ssa.Function) int {
	counted := savesCounted(pkg.Pkg, imported)
	many := false
	saves := newPathCounter(func(call ssa.CallInstruction) bool {
		if !counted(call) {
			return false
		}
		if sub, ok := imported.of(calleeFunc(call.Common())); ok && sub.Saves >= 2 && !isRepositorySave(call.Common()) {
			many = true
		}
		return true
	}, regionInline(pkg))
	switch reached := saves.Reaches(fn); {
	case many || len(saves.Repeats(fn)) > 0:
		return 2
	case reached:
		return 1
	}
	return 0
}

type summaryBuilder struct {
	m        *project.Model
	pkg      *ssa.Package
	imported *funcSummaries
	local    map[*ssa.Function]funcSummary
}

// inputIndex numbers the values a caller hands fn: its parameters after the receiver, then the variables it captures.
func inputIndex(fn *ssa.Function) map[ssa.Value]int {
	out := map[ssa.Value]int{}
	skip := 0
	if fn.Signature.Recv() != nil {
		skip = 1
	}
	n := 0
	for _, p := range fn.Params[min(skip, len(fn.Params)):] {
		if n < 64 {
			out[p] = n
		}
		n++
	}
	for _, fv := range fn.FreeVars {
		if n < 64 {
			out[fv] = n
		}
		n++
	}
	return out
}

func (b *summaryBuilder) flags(fn *ssa.Function) funcSummary {
	var sum funcSummary
	inputs := inputIndex(fn)
	for _, blk := range fn.Blocks {
		for _, instr := range blk.Instrs {
			switch instr := instr.(type) {
			case *ssa.Store:
				if fa, ok := instr.Addr.(*ssa.FieldAddr); ok {
					if idx, ok := inputs[canonical(fa.X)]; ok {
						sum.MutatesParams |= 1 << idx
					}
				}
			case ssa.CallInstruction:
				b.call(instr, &sum, inputs)
			}
		}
	}
	for _, anon := range fn.AnonFuncs {
		sub := b.local[anon]
		sum.RecordsEvents = sum.RecordsEvents || sub.RecordsEvents
		sum.DrainsEvents = sum.DrainsEvents || sub.DrainsEvents
	}
	return sum
}

func (b *summaryBuilder) call(call ssa.CallInstruction, sum *funcSummary, inputs map[ssa.Value]int) {
	common := call.Common()
	callee := calleeFunc(common)
	if kind, cbs := txCallbacks(call); kind != 0 {
		if kind == txOpens {
			markCtxInputs(firstCtxArg(common), inputs, &sum.OpensTxParams)
		}
		sum.JoinsTx = sum.JoinsTx || kind == txJoins
		for _, cb := range cbs {
			sub := b.local[cb.Fn]
			sum.Dispatches = sum.Dispatches || sub.Dispatches
			sum.MarksDone = sum.MarksDone || sub.MarksDone
			sum.CallsExternalIO = sum.CallsExternalIO || sub.CallsExternalIO
			sum.RecordsEvents = sum.RecordsEvents || sub.RecordsEvents
			sum.DrainsEvents = sum.DrainsEvents || sub.DrainsEvents
		}
	}
	if isRepositorySave(common) {
		for _, arg := range common.Args {
			if idx, ok := inputs[canonical(arg)]; ok {
				sum.MutatesParams |= 1 << idx
			}
		}
	}
	sum.Dispatches = sum.Dispatches || isDispatch(callee)
	sum.MarksDone = sum.MarksDone || isSymbol(callee, "outbox.MarkDone")
	sum.RecordsEvents = sum.RecordsEvents || isSymbol(callee, "event.Events.Add", "event.Collection.Add")
	sum.DrainsEvents = sum.DrainsEvents || isDrain(callee)
	sum.CallsExternalIO = sum.CallsExternalIO || externalIOCall(b.m, b.pkg.Pkg, call)
	if takesTxCtx(common) {
		markCtxInputs(firstCtxArg(common), inputs, &sum.TxCtxParams)
	}
	if callee != nil && callee.Name() != "Validate" && callee.Signature().Recv() != nil {
		if _, isPtr := types.Unalias(callee.Signature().Recv().Type()).(*types.Pointer); isPtr {
			res := callee.Signature().Results()
			if res.Len() == 0 || (res.Len() == 1 && isErrorType(res.At(0).Type())) {
				if idx, ok := inputs[receiverOf(common)]; ok {
					sum.MutatesParams |= 1 << idx
				}
			}
		}
	}
	if targets := resolveCallTargets(call, b.pkg); len(targets) > 0 {
		for _, t := range targets {
			args := common.Args
			if !common.IsInvoke() && t.Fn.Signature.Recv() != nil && len(args) > 0 {
				args = args[1:]
			}
			foldCallee(b.local[t.Fn], append(append([]ssa.Value(nil), args...), t.Bindings...), sum, inputs)
		}
		return
	}
	if sub, ok := b.imported.of(callee); ok {
		foldCallee(sub, common.Args[callArgOffset(common, callee):], sum, inputs)
	}
}

// foldCallee adds to sum what a callee with summary sub does when it is handed args, in the order inputIndex numbers them.
func foldCallee(sub funcSummary, args []ssa.Value, sum *funcSummary, inputs map[ssa.Value]int) {
	sum.JoinsTx = sum.JoinsTx || sub.JoinsTx
	sum.Dispatches = sum.Dispatches || sub.Dispatches
	sum.MarksDone = sum.MarksDone || sub.MarksDone
	sum.CallsExternalIO = sum.CallsExternalIO || sub.CallsExternalIO
	sum.RecordsEvents = sum.RecordsEvents || sub.RecordsEvents
	sum.DrainsEvents = sum.DrainsEvents || sub.DrainsEvents
	for i, arg := range args {
		if i >= 64 {
			break
		}
		bit := uint64(1) << i
		if sub.OpensTxParams&bit != 0 {
			markCtxInputs(arg, inputs, &sum.OpensTxParams)
		}
		if sub.TxCtxParams&bit != 0 {
			markCtxInputs(arg, inputs, &sum.TxCtxParams)
		}
		if sub.MutatesParams&bit != 0 {
			if idx, ok := inputs[canonical(arg)]; ok {
				sum.MutatesParams |= 1 << idx
			}
		}
	}
}

// markCtxInputs sets in mask the bit of each input the context ctx derives from without transaction.Detach.
func markCtxInputs(ctx ssa.Value, inputs map[ssa.Value]int, mask *uint64) {
	if ctx == nil {
		return
	}
	for in, idx := range inputs {
		if originOf(ctx, map[ssa.Value]bool{in: true}) == ctxTx {
			*mask |= 1 << idx
		}
	}
}

func firstCtxArg(common *ssa.CallCommon) ssa.Value {
	for _, arg := range common.Args {
		if isContext(arg.Type()) {
			return arg
		}
	}
	return nil
}

// opensTxOnCtx reports whether the callee with summary sub opens a transaction on the first context the call hands it.
func opensTxOnCtx(sub funcSummary, common *ssa.CallCommon, callee *types.Func) bool {
	for i, arg := range common.Args[min(callArgOffset(common, callee), len(common.Args)):] {
		if isContext(arg.Type()) {
			return i < 64 && sub.OpensTxParams&(1<<i) != 0
		}
	}
	return false
}

func callArgOffset(common *ssa.CallCommon, callee *types.Func) int {
	if !common.IsInvoke() && callee != nil && callee.Signature().Recv() != nil {
		return 1
	}
	return 0
}

// externalIOCall reports whether call is one tx/no-external-io-in-within keeps out of a transaction callback: task.Enqueuer.Enqueue or a call on an outbound Port.
func externalIOCall(m *project.Model, from *types.Package, call ssa.CallInstruction) bool {
	common := call.Common()
	callee := calleeFunc(common)
	if isSymbol(callee, "task.Enqueuer.Enqueue") {
		return true
	}
	if joinsTransaction(call) || isRepositoryType(recvType(callee)) || isDispatch(callee) {
		return false
	}
	return isOutboundPort(m, from, siteRecv(common))
}

func isDrain(callee *types.Func) bool {
	return isSymbol(callee, "event.Events.Drain", "event.Collection.Drain") || (callee != nil && callee.Name() == "Drain" && isEventSliceResult(callee.Signature().Results()))
}

func isEventSliceResult(res *types.Tuple) bool {
	for i := range res.Len() {
		t := types.Unalias(res.At(i).Type())
		if sl, ok := t.(*types.Slice); ok && isEventType(sl.Elem()) {
			return true
		}
		if isEventType(t) {
			return true
		}
	}
	return false
}
