package rules

import (
	"go/types"
	"reflect"
	"strings"

	"golang.org/x/tools/go/analysis"
	"golang.org/x/tools/go/analysis/passes/buildssa"
	"golang.org/x/tools/go/ssa"

	"github.com/go-jimu/jimu/internal/project"
)

type funcSummary struct {
	OpensTx           bool   `json:"opens_tx,omitempty"`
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

var funcSummaryAnalyzer = &analysis.Analyzer{
	Name:       "jimu_func_summaries",
	Doc:        "Computes and exports compact cross-package behavior summaries for functions and methods.",
	Requires:   []*analysis.Analyzer{buildssa.Analyzer},
	FactTypes:  []analysis.Fact{(*funcSummary)(nil)},
	ResultType: reflect.TypeFor[*funcSummaries](),
	Run:        runFuncSummaries,
}

func runFuncSummaries(pass *analysis.Pass) (any, error) {
	out := &funcSummaries{byFunc: map[*types.Func]funcSummary{}}
	s, _ := pass.ResultOf[buildssa.Analyzer].(*buildssa.SSA)
	if s == nil || isTestSupport(pass.Pkg) {
		return out, nil
	}
	importExternalSummaries(pass, s, out.byFunc)
	local := map[*ssa.Function]funcSummary{}
	for changed := true; changed; {
		changed = false
		for _, fn := range s.SrcFuncs {
			next := summarizeFunc(s.Pkg, fn, local, out.byFunc)
			if next != local[fn] {
				local[fn] = next
				changed = true
			}
		}
	}
	for _, fn := range s.SrcFuncs {
		obj, ok := fn.Object().(*types.Func)
		if !ok || fn.Parent() != nil {
			continue
		}
		if strings.HasSuffix(pass.Fset.Position(fn.Pos()).Filename, "_test.go") {
			continue
		}
		sum := local[fn]
		out.byFunc[obj.Origin()] = sum
		if obj.Exported() && !sum.isZero() {
			exported := sum
			pass.ExportObjectFact(obj.Origin(), &exported)
		}
	}
	return out, nil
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

func summarizeFunc(pkg *ssa.Package, fn *ssa.Function, local map[*ssa.Function]funcSummary, imported map[*types.Func]funcSummary) funcSummary {
	var sum funcSummary
	if len(fn.Blocks) == 0 {
		return sum
	}
	recvOffset := 0
	if fn.Signature.Recv() != nil {
		recvOffset = 1
	}
	paramIndex := map[ssa.Value]int{}
	for i := recvOffset; i < len(fn.Params) && i-recvOffset < 64; i++ {
		paramIndex[fn.Params[i]] = i - recvOffset
	}
	directSaves := 0
	loopedSave := false
	for _, blk := range fn.Blocks {
		inCycle := inLoop(blk)
		for _, instr := range blk.Instrs {
			switch instr := instr.(type) {
			case *ssa.Store:
				if fa, ok := instr.Addr.(*ssa.FieldAddr); ok {
					if idx, ok := paramIndex[canonical(fa.X)]; ok {
						sum.MutatesParams |= 1 << idx
					}
				}
			case ssa.CallInstruction:
				foldCallSummary(instr, pkg, &sum, paramIndex, local, imported, inCycle, &directSaves, &loopedSave)
			}
		}
	}
	if loopedSave || directSaves >= 2 {
		sum.Saves = 2
	} else if directSaves == 1 && sum.Saves < 1 {
		sum.Saves = 1
	}
	for _, anon := range fn.AnonFuncs {
		if sub, ok := local[anon]; ok {
			sum.HasExternalEffect = sum.HasExternalEffect || sub.HasExternalEffect
			sum.RecordsEvents = sum.RecordsEvents || sub.RecordsEvents
			sum.DrainsEvents = sum.DrainsEvents || sub.DrainsEvents
		}
	}
	return sum
}

func foldCallSummary(
	call ssa.CallInstruction,
	pkg *ssa.Package,
	sum *funcSummary,
	paramIndex map[ssa.Value]int,
	local map[*ssa.Function]funcSummary,
	imported map[*types.Func]funcSummary,
	inCycle bool,
	directSaves *int,
	loopedSave *bool,
) {
	common := call.Common()
	callee := calleeFunc(common)
	if kind, cbs := txCallbacks(call); kind != 0 {
		if kind == txOpens && firstCtx(common, nil) != ctxDetached {
			sum.OpensTx = true
		}
		if kind == txJoins {
			sum.JoinsTx = true
		}
		sum.HasExternalEffect = true
		for _, cb := range cbs {
			if sub, ok := local[cb.Fn]; ok {
				foldNestedTxSummary(sum, sub, inCycle, directSaves, loopedSave)
			}
		}
	}
	if isRepositorySave(common) {
		*directSaves++
		if inCycle {
			*loopedSave = true
		}
		sum.HasExternalEffect = true
		for _, arg := range common.Args {
			if idx, ok := paramIndex[canonical(arg)]; ok {
				sum.MutatesParams |= 1 << idx
			}
		}
	}
	if isDispatch(callee) {
		sum.Dispatches = true
		sum.HasExternalEffect = true
	}
	if isSymbol(callee, "outbox.MarkDone") {
		sum.MarksDone = true
		sum.HasExternalEffect = true
	}
	if isSymbol(callee, "event.Events.Add", "event.Collection.Add") {
		sum.RecordsEvents = true
	}
	if isSymbol(callee, "event.Events.Drain", "event.Collection.Drain") || (callee != nil && callee.Name() == "Drain" && isEventSliceResult(callee.Signature().Results())) {
		sum.DrainsEvents = true
	}
	if isSymbol(callee, "task.Enqueuer.Enqueue", "message.Publisher.Publish") {
		sum.HasExternalEffect = true
		sum.CallsExternalIO = true
	}
	if isRepositoryType(siteRecv(common)) {
		sum.HasExternalEffect = true
	}
	if callee != nil && directIO(callee) {
		sum.HasExternalEffect = true
		sum.CallsExternalIO = true
	}
	if takesTxCtx(common) {
		markTxCtxArg(common, paramIndex, &sum.TxCtxParams)
	}
	if callee != nil && callee.Name() != "Validate" && callee.Signature().Recv() != nil {
		if _, isPtr := types.Unalias(callee.Signature().Recv().Type()).(*types.Pointer); isPtr {
			res := callee.Signature().Results()
			if res.Len() == 0 || (res.Len() == 1 && isErrorType(res.At(0).Type())) {
				if idx, ok := paramIndex[receiverOf(common)]; ok {
					sum.MutatesParams |= 1 << idx
				}
			}
		}
	}
	if targets := resolveCallTargets(call, pkg); len(targets) > 0 {
		for _, t := range targets {
			if sub, ok := local[t.Fn]; ok {
				foldCalleeSummary(common, t.Fn.Object(), sub, sum, paramIndex, inCycle, directSaves, loopedSave)
			}
		}
		return
	}
	if callee != nil {
		if sub, ok := imported[callee.Origin()]; ok {
			foldCalleeSummary(common, callee, sub, sum, paramIndex, inCycle, directSaves, loopedSave)
		}
	}
}

func foldNestedTxSummary(sum *funcSummary, sub funcSummary, inCycle bool, directSaves *int, loopedSave *bool) {
	sum.Dispatches = sum.Dispatches || sub.Dispatches
	sum.MarksDone = sum.MarksDone || sub.MarksDone
	sum.HasExternalEffect = sum.HasExternalEffect || sub.HasExternalEffect
	sum.RecordsEvents = sum.RecordsEvents || sub.RecordsEvents
	sum.DrainsEvents = sum.DrainsEvents || sub.DrainsEvents
	if sub.Saves >= 2 || (sub.Saves == 1 && inCycle) {
		*loopedSave = true
	} else if sub.Saves == 1 {
		*directSaves++
	}
}

func foldCalleeSummary(
	common *ssa.CallCommon,
	obj types.Object,
	sub funcSummary,
	sum *funcSummary,
	paramIndex map[ssa.Value]int,
	inCycle bool,
	directSaves *int,
	loopedSave *bool,
) {
	sum.OpensTx = sum.OpensTx || sub.OpensTx
	sum.JoinsTx = sum.JoinsTx || sub.JoinsTx
	sum.Dispatches = sum.Dispatches || sub.Dispatches
	sum.MarksDone = sum.MarksDone || sub.MarksDone
	sum.HasExternalEffect = sum.HasExternalEffect || sub.HasExternalEffect
	sum.CallsExternalIO = sum.CallsExternalIO || sub.CallsExternalIO
	sum.RecordsEvents = sum.RecordsEvents || sub.RecordsEvents
	sum.DrainsEvents = sum.DrainsEvents || sub.DrainsEvents
	if sub.Saves >= 2 || (sub.Saves == 1 && inCycle) {
		*loopedSave = true
	} else if sub.Saves == 1 {
		*directSaves++
	}
	fn, _ := obj.(*types.Func)
	offset := callArgOffset(common, fn)
	for i := offset; i < len(common.Args) && i-offset < 64; i++ {
		bit := uint64(1) << (i - offset)
		arg := common.Args[i]
		if sub.TxCtxParams&bit != 0 {
			for p, pIdx := range paramIndex {
				if originOf(arg, map[ssa.Value]bool{p: true}) == ctxTx {
					sum.TxCtxParams |= 1 << pIdx
				}
			}
		}
		if sub.MutatesParams&bit != 0 {
			if pIdx, ok := paramIndex[canonical(arg)]; ok {
				sum.MutatesParams |= 1 << pIdx
			}
		}
	}
}

func markTxCtxArg(common *ssa.CallCommon, paramIndex map[ssa.Value]int, mask *uint64) {
	for _, arg := range common.Args {
		if !isContext(arg.Type()) {
			continue
		}
		for p, pIdx := range paramIndex {
			if originOf(arg, map[ssa.Value]bool{p: true}) == ctxTx {
				*mask |= 1 << pIdx
			}
		}
		return
	}
}

func callArgOffset(common *ssa.CallCommon, callee *types.Func) int {
	if !common.IsInvoke() && callee != nil && callee.Signature().Recv() != nil {
		return 1
	}
	return 0
}

func summariesOf(pass *analysis.Pass) *funcSummaries {
	fs, _ := pass.ResultOf[funcSummaryAnalyzer].(*funcSummaries)
	return fs
}

func directIO(fn *types.Func) bool {
	if fn == nil || fn.Pkg() == nil || !ioPackages[fn.Pkg().Path()] {
		return false
	}
	if s, ok := symbolOf(fn); ok && project.IsValue(s) {
		return false
	}
	return true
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
