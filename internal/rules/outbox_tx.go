package rules

import (
	"go/types"

	"golang.org/x/tools/go/analysis"
	"golang.org/x/tools/go/ssa"

	"github.com/go-jimu/jimu/internal/project"
)

var dispatchInsideTx = Rule{
	ID:        "outbox/dispatch-inside-tx",
	Checks:    "`Save` and `DispatchAll` share one `Within`/`DoWithin`",
	Severity:  SeverityError,
	Stage:     StageExperimental,
	Mechanism: MechTx,
	Cost:      CostSSA,
	When:      []project.Capability{project.CapOutbox},
	Scope:     ScopePackage,
	Analyzer: regionRule("outbox/dispatch-inside-tx", "Events commit with the aggregate that raised them.", func(pass *analysis.Pass, _ *project.Model, r *txRegions) {
		rep := newReporter(pass)
		g := Guidance{
			Design:    "The events and the aggregate commit separately, so the outbox can disagree with the aggregate's state",
			Principle: "a Domain Event commits with the aggregate that raised it",
			Change:    "Call Save and then DispatchAll inside the same transaction callback",
		}
		for _, fn := range r.SSA.SrcFuncs {
			if fn.Parent() != nil {
				continue
			}
			saves, dispatches := saveAndDispatchSites(fn)
			if len(saves) == 0 || len(dispatches) == 0 {
				continue
			}
			saveRegions := map[*txRegion]bool{}
			for _, s := range saves {
				saveRegions[r.RegionOf(s)] = true
			}
			for _, d := range dispatches {
				if region := r.RegionOf(d); region == nil || !saveRegions[region] {
					rep.report(d.Pos(), "DispatchAll runs outside the transaction that saves the aggregate", g)
				}
			}
			for _, s := range saves {
				if r.RegionOf(s) == nil {
					rep.report(s.Pos(), "Save runs outside the transaction that dispatches the aggregate's events", g)
				}
			}
		}
	}),
}

func saveAndDispatchSites(fn *ssa.Function) (saves, dispatches []ssa.CallInstruction) {
	var visit func(*ssa.Function)
	visit = func(f *ssa.Function) {
		eachCall(f, func(call ssa.CallInstruction) {
			callee := calleeFunc(call.Common())
			switch {
			case isRepositorySave(callee):
				saves = append(saves, call)
			case isDispatch(callee):
				dispatches = append(dispatches, call)
			}
		})
		for _, anon := range f.AnonFuncs {
			visit(anon)
		}
	}
	visit(fn)
	return saves, dispatches
}

const markDonePrinciple = "an Event Handler's writes and its outbox record commit together"

var markDoneTail = Rule{
	ID:        "outbox/markdone-tail",
	Checks:    "`outbox.MarkDone(ctx)` is the last step inside the transaction callback",
	Severity:  SeverityWarning,
	Stage:     StageExperimental,
	Mechanism: MechTx,
	Cost:      CostSSA,
	When:      []project.Capability{project.CapOutbox},
	Scope:     ScopePackage,
	Analyzer: regionRule("outbox/markdone-tail", "MarkDone closes the handler's transaction.", func(pass *analysis.Pass, _ *project.Model, r *txRegions) {
		rep := newReporter(pass)
		for _, fn := range r.SSA.SrcFuncs {
			eachCall(fn, func(call ssa.CallInstruction) {
				if !isSymbol(calleeFunc(call.Common()), "outbox.MarkDone") {
					return
				}
				switch {
				case r.RegionOf(call) == nil:
					rep.report(call.Pos(), "outbox.MarkDone runs outside a transaction callback", Guidance{
						Design:    "The handler marks its outbox record done apart from its writes, so a crash between them loses or repeats the work",
						Principle: markDonePrinciple,
						Change:    "Open Within around the handler's writes and return outbox.MarkDone(ctx) from its callback",
					})
				case callsAfter(call):
					rep.report(call.Pos(), "more calls follow outbox.MarkDone in the transaction callback", Guidance{
						Design:    "Writes follow the done mark, so the record reads done before the handler's work",
						Principle: markDonePrinciple,
						Change:    "Put the writes before outbox.MarkDone and return its error",
					})
				}
			})
		}
	}),
}

var errorPackages = map[string]bool{"errors": true, "fmt": true, "github.com/samber/oops": true}

func callsAfter(call ssa.CallInstruction) bool {
	start := call.Block()
	after := false
	for _, instr := range start.Instrs {
		if instr == call {
			after = true
			continue
		}
		if after && significantCall(instr) {
			return true
		}
	}
	seen := map[*ssa.BasicBlock]bool{start: true}
	queue := append([]*ssa.BasicBlock(nil), start.Succs...)
	for len(queue) > 0 {
		blk := queue[0]
		queue = queue[1:]
		if seen[blk] {
			continue
		}
		seen[blk] = true
		for _, instr := range blk.Instrs {
			if significantCall(instr) {
				return true
			}
		}
		queue = append(queue, blk.Succs...)
	}
	return false
}

func significantCall(instr ssa.Instruction) bool {
	call, ok := instr.(ssa.CallInstruction)
	if !ok {
		return false
	}
	if _, builtin := call.Common().Value.(*ssa.Builtin); builtin {
		return false
	}
	f := calleeFunc(call.Common())
	if f == nil {
		return true
	}
	if f.Pkg() != nil && errorPackages[f.Pkg().Path()] {
		return false
	}
	if sig, ok := f.Type().(*types.Signature); ok && sig.Recv() != nil && f.Name() == "Error" {
		return false
	}
	return true
}
