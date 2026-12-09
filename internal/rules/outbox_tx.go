package rules

import (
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
			switch {
			case isRepositorySave(call.Common()):
				saves = append(saves, call)
			case isDispatch(calleeFunc(call.Common())):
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
	Checks:    "`outbox.MarkDone(ctx)` runs inside a transaction callback, and the `Within`/`DoWithin` that holds it is the last effect of the function that opens it, such as the Event Handler's `Handle`: an effect is a transaction, a dispatch, or a call on a Repository, a Port, `message.Publisher` or `task.Enqueuer`, made directly or through same-package functions; a retry loop's next attempt, deferred calls and the function's callers lie outside the check",
	Severity:  SeverityError,
	Mechanism: MechTx,
	Cost:      CostSSA,
	When:      []project.Capability{project.CapOutbox},
	Scope:     ScopePackage,
	Analyzer: regionRule("outbox/markdone-tail", "The transaction that calls MarkDone completes the event.", func(pass *analysis.Pass, m *project.Model, r *txRegions) {
		rep := newReporter(pass)
		fx := &effects{m: m, pkg: r.SSA.Pkg, memo: map[*ssa.Function]bool{}}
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
				reportAfterMarkDone(rep, fx, region)
			})
		}
		for _, region := range r.All {
			if !isSymbol(region.Callback.Object(), "outbox.MarkDone") {
				continue
			}
			if outer := r.RegionOf(region.Open); outer != nil {
				region = outer
			}
			reportAfterMarkDone(rep, fx, region)
		}
	}),
}

// reportAfterMarkDone reports the first effect after the transaction that completes the event.
func reportAfterMarkDone(rep *reporter, fx *effects, region *txRegion) {
	if after := fx.after(region.Open); after != nil {
		rep.report(after.Pos(), siteName(after.Common())+" runs after the transaction that calls outbox.MarkDone", Guidance{
			Design: "That transaction completes the event, so the outbox records it done and a failure of this call is lost",
			Change: "Run this effect before the transaction that calls outbox.MarkDone, and make that transaction the last thing Handle does",
		})
	}
}

// effects classifies calls by whether they reach a system: a transaction, a dispatch, a Repository, a Port, a publisher or a task queue.
//
// A Port is an interface declared in a context's domain or application
// package and implemented outside the domain, as tx/no-external-io-in-within
// defines it. A same-package function is an effect when its body, func
// literals included, holds one; memo records each function's answer.
type effects struct {
	m    *project.Model
	pkg  *ssa.Package
	memo map[*ssa.Function]bool
}

// after returns the first effect reachable from open before control returns to the head of a loop around it.
func (e *effects) after(open ssa.CallInstruction) ssa.CallInstruction {
	var found ssa.CallInstruction
	eachAfterOnce(open, func(instr ssa.Instruction) {
		if c, ok := instr.(ssa.CallInstruction); ok && found == nil && e.call(c) {
			found = c
		}
	})
	return found
}

func (e *effects) call(call ssa.CallInstruction) bool {
	common := call.Common()
	if kind, _, _ := txCallback(call); kind != 0 {
		return true
	}
	f := calleeFunc(common)
	recv := siteRecv(common)
	if isDispatch(f) || isSymbol(f, "message.Publisher.Publish", "task.Enqueuer.Enqueue") || isRepositoryType(recv) || isOutboundPort(e.m, e.pkg.Pkg, recv) {
		return true
	}
	callee, _ := funcValue(common.Value)
	if common.IsInvoke() || callee == nil || !followsIn(e.pkg, callee) {
		return false
	}
	return e.holds(callee)
}

func (e *effects) holds(fn *ssa.Function) bool {
	if out, ok := e.memo[fn]; ok {
		return out
	}
	e.memo[fn] = false
	out := false
	eachCall(fn, func(c ssa.CallInstruction) { out = out || e.call(c) })
	for _, anon := range fn.AnonFuncs {
		out = out || e.holds(anon)
	}
	e.memo[fn] = out
	return out
}

// eachAfterOnce visits the instructions reachable from start without following an edge back to the head of a loop.
func eachAfterOnce(start ssa.Instruction, visit func(ssa.Instruction)) {
	after := false
	for _, instr := range start.Block().Instrs {
		if after {
			visit(instr)
		}
		if instr == start {
			after = true
		}
	}
	seen := map[*ssa.BasicBlock]bool{}
	var queue []*ssa.BasicBlock
	push := func(from *ssa.BasicBlock) {
		for _, succ := range from.Succs {
			if !succ.Dominates(from) {
				queue = append(queue, succ)
			}
		}
	}
	push(start.Block())
	for len(queue) > 0 {
		blk := queue[0]
		queue = queue[1:]
		if seen[blk] {
			continue
		}
		seen[blk] = true
		for _, instr := range blk.Instrs {
			visit(instr)
		}
		push(blk)
	}
}
