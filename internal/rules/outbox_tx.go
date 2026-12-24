package rules

import (
	"golang.org/x/tools/go/analysis"
	"golang.org/x/tools/go/ssa"

	"github.com/go-jimu/jimu/internal/project"
)

var dispatchInsideTx = Rule{
	ID:        "outbox/dispatch-inside-tx",
	Kind:      KindDesign,
	Checks:    "a Repository write, as `tx/single-aggregate-per-within` reads one, and `DispatchAll` share one `Within`/`DoWithin`, with the write running before `DispatchAll`, also opened through an interface restating `Transactor.Within`; an interface method with the name and signature of `event.Dispatcher`'s `Dispatch` or `DispatchAll` dispatches as they do; a func literal holding them that any other call runs is reported at that call, as a transaction that lies outside what the rules follow",
	Severity:  SeverityError,
	Mechanism: MechTx,
	Cost:      CostSSA,
	When:      []project.Capability{project.CapOutbox},
	Scope:     ScopePackage,
	Analyzer: regionRule("outbox/dispatch-inside-tx", "Events commit with the aggregate that raised them.", func(pass *analysis.Pass, m *project.Model, r *txRegions) {
		rep := newReporter(pass)
		apart := func(write ssa.CallInstruction) Guidance {
			return Guidance{
				Design:    "The events and the aggregate commit separately, so the outbox can disagree with the aggregate's state",
				Principle: "a Domain Event commits with the aggregate that raised it",
				Change:    "Call " + methodName(write) + " and then DispatchAll inside the same transaction callback",
			}
		}
		early := func(write ssa.CallInstruction) Guidance {
			return Guidance{
				Design:    "Events are dispatched before the aggregate is written, so a failed " + methodName(write) + " or later change leaves dispatched events ahead of persistence",
				Principle: "a Domain Event commits after the aggregate that raised it is written",
				Change:    "Call " + methodName(write) + " and then DispatchAll inside the same transaction callback",
			}
		}
		for _, fn := range r.SSA.SrcFuncs {
			if fn.Parent() != nil {
				continue
			}
			writes, dispatches := writeAndDispatchSites(m, fn)
			if len(writes) == 0 || len(dispatches) == 0 {
				continue
			}
			writeRegions := map[*txRegion][]ssa.CallInstruction{}
			for _, w := range writes {
				reg := r.RegionOf(w)
				writeRegions[reg] = append(writeRegions[reg], w)
			}
			unknown := map[ssa.CallInstruction]bool{}
			for _, d := range dispatches {
				together := writeRegions[r.RegionOf(d)]
				if r.RegionOf(d) == nil || len(together) == 0 {
					if !reportUnknownOpener(rep, unknown, d, writes[0]) {
						rep.report(d.Pos(), "DispatchAll runs outside the transaction that writes the aggregate", apart(writes[0]))
					}
					continue
				}
				if dispatchPrecedesAllWrites(d, together) {
					rep.report(d.Pos(), "DispatchAll runs before "+methodName(together[0])+" in the transaction", early(together[0]))
				}
			}
			for _, w := range writes {
				if r.RegionOf(w) == nil && !reportUnknownOpener(rep, unknown, w, w) {
					rep.report(w.Pos(), siteName(w.Common())+" runs outside the transaction that dispatches the aggregate's events", apart(w))
				}
			}
		}
	}),
}

func dispatchPrecedesAllWrites(dispatch ssa.CallInstruction, writes []ssa.CallInstruction) bool {
	anySameFn := false
	for _, w := range writes {
		if w.Parent() != dispatch.Parent() {
			continue
		}
		anySameFn = true
		if runsBefore(w, dispatch) {
			return false
		}
	}
	if !anySameFn {
		return false
	}
	for _, w := range writes {
		if w.Parent() == dispatch.Parent() && runsBefore(dispatch, w) {
			return true
		}
	}
	return false
}

// reportUnknownOpener reports, once for each call in seen, the call that runs site's func literal when that call is no transaction the rules know, and reports whether site lies in such a func literal.
func reportUnknownOpener(rep *reporter, seen map[ssa.CallInstruction]bool, site, write ssa.CallInstruction) bool {
	for fn := site.Parent(); fn != nil; fn = fn.Parent() {
		open := handedTo(fn)
		if open == nil {
			continue
		}
		if kind, _ := txCallbacks(open); kind != 0 {
			return false
		}
		if !seen[open] {
			seen[open] = true
			rep.report(open.Pos(), siteName(open.Common())+" runs the callback that writes the aggregate or dispatches its events, and is no transaction jimu lint recognises", Guidance{
				Design:    "The use case opens its transaction through its own abstraction, so nothing shows that the events and the aggregate commit together",
				Principle: "a Domain Event commits with the aggregate that raised it, in a transaction the adopted Transactor opens",
				Change:    "Open the transaction with transaction.Transactor.Within, or idempotency.DoWithin, and call " + methodName(write) + " and then DispatchAll inside its callback",
			})
		}
		return true
	}
	return false
}

func writeAndDispatchSites(m *project.Model, fn *ssa.Function) (writes, dispatches []ssa.CallInstruction) {
	var visit func(*ssa.Function)
	visit = func(f *ssa.Function) {
		eachCall(f, func(call ssa.CallInstruction) {
			switch {
			case isRepositoryWrite(m, call.Common()):
				writes = append(writes, call)
			case isDispatch(calleeFunc(call.Common())):
				dispatches = append(dispatches, call)
			}
		})
		for _, anon := range f.AnonFuncs {
			visit(anon)
		}
	}
	visit(fn)
	return writes, dispatches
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
		fx := &effects{m: m, pkg: r.SSA.Pkg, summaries: r.Summaries, memo: map[*ssa.Function]bool{}}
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
			for _, cb := range region.Callbacks {
				if !isSymbol(cb.Object(), "outbox.MarkDone") {
					continue
				}
				target := region
				if outer := r.RegionOf(region.Open); outer != nil {
					target = outer
				}
				reportAfterMarkDone(rep, fx, target)
			}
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
	m         *project.Model
	pkg       *ssa.Package
	summaries *funcSummaries
	memo      map[*ssa.Function]bool
}

// after returns the first effect reachable from open before control returns to the head of a loop around it.
func (e *effects) after(open ssa.CallInstruction) ssa.CallInstruction {
	var found ssa.CallInstruction
	forwardReach(open, reachOption{stopOnBackEdge: true}, func(instr ssa.Instruction) {
		if c, ok := instr.(ssa.CallInstruction); ok && found == nil && e.call(c) {
			found = c
		}
	})
	return found
}

func (e *effects) call(call ssa.CallInstruction) bool {
	common := call.Common()
	if kind, _ := txCallbacks(call); kind != 0 {
		return true
	}
	f := calleeFunc(common)
	recv := siteRecv(common)
	if isDispatch(f) || isSymbol(f, "message.Publisher.Publish", "task.Enqueuer.Enqueue") || isRepositoryType(recv) || isOutboundPort(e.m, e.pkg.Pkg, recv) {
		return true
	}
	for _, t := range resolveCallTargets(call, e.pkg) {
		if e.holds(t.Fn) {
			return true
		}
	}
	if f != nil && f.Pkg() != e.pkg.Pkg {
		if sub, ok := e.summaries.of(f); ok && sub.HasExternalEffect {
			return true
		}
	}
	return false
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
