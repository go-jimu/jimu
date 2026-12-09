package rules

import (
	"go/types"

	"golang.org/x/tools/go/analysis"
	"golang.org/x/tools/go/ssa"

	"github.com/go-jimu/jimu/internal/project"
)

var dispatchInsideTx = Rule{
	ID:        "outbox/dispatch-inside-tx",
	Kind:      KindDesign,
	Checks:    "`Save` and `DispatchAll` share one `Within`/`DoWithin`",
	Severity:  SeverityError,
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

var markDoneTail = Rule{
	ID:        "outbox/markdone-tail",
	Kind:      KindContract,
	GoDoc:     GoDoc{Package: project.ComponentsModule + "/event/outbox", Symbol: "MarkDone"},
	Checks:    "`outbox.MarkDone(ctx)` runs inside a transaction callback, and the `Within`/`DoWithin` that holds it is the last call with effects in its function, such as the Event Handler's `Handle`",
	Severity:  SeverityError,
	Mechanism: MechTx,
	Cost:      CostSSA,
	When:      []project.Capability{project.CapOutbox},
	Scope:     ScopePackage,
	Analyzer: regionRule("outbox/markdone-tail", "The transaction that calls MarkDone completes the event.", func(pass *analysis.Pass, _ *project.Model, r *txRegions) {
		rep := newReporter(pass)
		for _, fn := range r.SSA.SrcFuncs {
			eachCall(fn, func(call ssa.CallInstruction) {
				if !isSymbol(calleeFunc(call.Common()), "outbox.MarkDone") {
					return
				}
				region := r.RegionOf(call)
				if region == nil {
					rep.report(call.Pos(), "outbox.MarkDone runs outside a transaction callback", Guidance{
						Design: "MarkDone stores the event's progress in the transaction ctx is in, so without one it fails and the handler's writes commit apart from that progress",
						Change: "Open Within around the handler's writes and call outbox.MarkDone(ctx) inside its callback",
					})
					return
				}
				if after := effectAfter(region.Open); after != nil {
					rep.report(after.Pos(), callName(calleeFunc(after.Common()))+" runs after the transaction that calls outbox.MarkDone", Guidance{
						Design: "That transaction completes the event, so the outbox records it done and a failure of this call is lost",
						Change: "Run this effect before the transaction that calls outbox.MarkDone, and make that transaction the last thing Handle does",
					})
				}
			})
		}
	}),
}

var errorPackages = map[string]bool{"errors": true, "fmt": true, "github.com/samber/oops": true}

func effectAfter(call ssa.CallInstruction) ssa.CallInstruction {
	var found ssa.CallInstruction
	eachAfter(call, func(instr ssa.Instruction) {
		if c, ok := instr.(ssa.CallInstruction); ok && found == nil && significantCall(c) {
			found = c
		}
	})
	return found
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
