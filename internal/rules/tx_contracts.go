package rules

import (
	"go/token"
	"go/types"

	"golang.org/x/tools/go/analysis"
	"golang.org/x/tools/go/ssa"

	"github.com/go-jimu/jimu/internal/project"
)

var noGoroutineTxCtx = Rule{
	ID:        "tx/no-goroutine-tx-ctx",
	Kind:      KindContract,
	GoDoc:     GoDoc{Package: project.ComponentsModule + "/transaction"},
	Checks:    "inside a transaction callback, the callback's ctx runs sequentially: `go` statements, `errgroup.Group.Go` and `sync.WaitGroup.Go` callbacks use `transaction.Detach(ctx)` or a ctx from outside the callback",
	Severity:  SeverityError,
	Mechanism: MechTx,
	Cost:      CostSSA,
	When:      []project.Capability{project.CapTransaction},
	Scope:     ScopePackage,
	Analyzer: regionRule("tx/no-goroutine-tx-ctx", "Transaction contexts are used sequentially.", func(pass *analysis.Pass, _ *project.Model, r *txRegions) {
		rep := newReporter(pass)
		g := Guidance{
			Design: "A goroutine inside a transaction callback shares a transaction-bound ctx concurrently or past the callback, causing races on the database connection or ErrTransactionDone",
			Change: "Keep transactional writes sequential on the callback's ctx, or pass transaction.Detach(ctx) to background work that commits on its own",
		}
		for _, region := range r.Regions {
			w := &txGoWalker{pkg: r.SSA.Pkg, rep: rep, guide: g, seen: map[string]bool{}}
			for _, cb := range region.Callbacks {
				tx := map[ssa.Value]bool{}
				if len(cb.Params) > 0 && isContext(cb.Params[0].Type()) {
					tx[cb.Params[0]] = true
				}
				w.walk(cb, tx)
			}
		}
	}),
}

type txGoWalker struct {
	pkg   *ssa.Package
	rep   *reporter
	guide Guidance
	seen  map[string]bool
}

func (w *txGoWalker) walk(fn *ssa.Function, tx map[ssa.Value]bool) {
	key := fn.String() + "|" + txMask(fn, tx)
	if w.seen[key] {
		return
	}
	w.seen[key] = true
	for _, blk := range fn.Blocks {
		for _, instr := range blk.Instrs {
			switch instr := instr.(type) {
			case *ssa.Go:
				if usesTxCtxInSpawn(&instr.Call, tx) {
					w.rep.report(instr.Pos(), "go statement inside a transaction callback uses the transaction's ctx", w.guide)
				}
			case ssa.CallInstruction:
				common := instr.Common()
				callee := calleeFunc(common)
				if isSymbol(callee, "errgroup.Group.Go", "sync.WaitGroup.Go") {
					if spawnsWithTxCtx(common.Args, tx) {
						w.rep.report(instr.Pos(), callName(callee)+" inside a transaction callback captures the transaction's ctx", w.guide)
					}
					continue
				}
				if kind, cbs := txCallbacks(instr); kind != 0 {
					if firstCtx(common, tx) == ctxDetached {
						continue
					}
					for _, cb := range cbs {
						inner := map[ssa.Value]bool{}
						if len(cb.Fn.Params) > 0 && isContext(cb.Fn.Params[0].Type()) {
							inner[cb.Fn.Params[0]] = true
						}
						for i, b := range cb.Bindings {
							if i < len(cb.Fn.FreeVars) && originOf(b, tx) == ctxTx {
								inner[cb.Fn.FreeVars[i]] = true
							}
						}
						w.walk(cb.Fn, inner)
					}
					continue
				}
				for _, target := range resolveCallTargets(instr, w.pkg) {
					offset := 0
					if common.IsInvoke() && target.Fn.Signature.Recv() != nil {
						offset = 1
					}
					inner := map[ssa.Value]bool{}
					for i, arg := range common.Args {
						if idx := i + offset; idx < len(target.Fn.Params) && originOf(arg, tx) == ctxTx {
							inner[target.Fn.Params[idx]] = true
						}
					}
					for i, b := range target.Bindings {
						if i < len(target.Fn.FreeVars) && originOf(b, tx) == ctxTx {
							inner[target.Fn.FreeVars[i]] = true
						}
					}
					w.walk(target.Fn, inner)
				}
			}
		}
	}
}

func usesTxCtxInSpawn(common *ssa.CallCommon, tx map[ssa.Value]bool) bool {
	for _, arg := range common.Args {
		if originOf(arg, tx) == ctxTx {
			return true
		}
	}
	for _, rf := range resolveFuncValues(common.Value) {
		for _, b := range rf.Bindings {
			if originOf(b, tx) == ctxTx {
				return true
			}
		}
	}
	return false
}

func spawnsWithTxCtx(args []ssa.Value, tx map[ssa.Value]bool) bool {
	for _, arg := range args {
		for _, rf := range resolveFuncValues(arg) {
			for _, b := range rf.Bindings {
				if originOf(b, tx) == ctxTx {
					return true
				}
			}
		}
	}
	return false
}

var dispatchRecordedEvents = Rule{
	ID:        "outbox/dispatch-recorded-events",
	Kind:      KindDesign,
	Checks:    "when a function calls an event-recording method on an aggregate (a domain method that directly or transitively calls `event.Events.Add` or `event.Collection.Add`) and saves that aggregate with `Save`, the transaction also dispatches or drains its events (`DispatchAll`, `Dispatch` or `Drain`), or returns the recorded events to its caller",
	Severity:  SeverityError,
	Mechanism: MechTx,
	Cost:      CostSSA,
	When:      []project.Capability{project.CapOutbox},
	Scope:     ScopePackage,
	Analyzer: regionRule("outbox/dispatch-recorded-events", "Recorded domain events are dispatched when their aggregate is saved.", func(pass *analysis.Pass, m *project.Model, r *txRegions) {
		rep := newReporter(pass)
		g := Guidance{
			Design:    "The aggregate records Domain Events before Save and leaves them undrained, so must-run and best-effort reactions miss the change",
			Principle: "a Domain Event commits with the aggregate that raised it",
			Change:    "Call dispatcher.DispatchAll(ctx, agg.Events.Drain()) inside the same transaction callback right after Save",
		}
		for _, fn := range r.SSA.SrcFuncs {
			if fn.Parent() != nil || isEventSliceResult(fn.Signature.Results()) {
				continue
			}
			saves, dispatches := saveAndDispatchSites(fn)
			if len(saves) == 0 || len(dispatches) > 0 || dispatchesOrDrainsViaSummary(fn, r.Summaries) {
				continue
			}
			recordedTypes := recordedAggregateTypes(m, fn, r.Summaries)
			if len(recordedTypes) == 0 {
				continue
			}
			for _, save := range saves {
				aggType := savedAggregateNamed(m, save.Common())
				if aggType == nil || !recordedTypes[aggType] || returnsAggregateType(fn, aggType) {
					continue
				}
				rep.report(save.Pos(), typeName(aggType)+" is saved after recording Domain Events without dispatching them", g)
			}
		}
	}),
}

func dispatchesOrDrainsViaSummary(fn *ssa.Function, summaries *funcSummaries) bool {
	found := false
	var visit func(*ssa.Function)
	visit = func(f *ssa.Function) {
		eachCall(f, func(call ssa.CallInstruction) {
			callee := calleeFunc(call.Common())
			if callee == nil {
				return
			}
			if isSymbol(callee, "event.Events.Drain", "event.Collection.Drain") || (callee.Name() == "Drain" && isEventSliceResult(callee.Signature().Results())) {
				found = true
				return
			}
			if sub, ok := summaries.of(callee); ok && (sub.Dispatches || sub.DrainsEvents) {
				found = true
			}
		})
		for _, anon := range f.AnonFuncs {
			visit(anon)
		}
	}
	visit(fn)
	return found
}

func recordedAggregateTypes(m *project.Model, fn *ssa.Function, summaries *funcSummaries) map[*types.Named]bool {
	out := map[*types.Named]bool{}
	var visit func(*ssa.Function)
	visit = func(f *ssa.Function) {
		eachCall(f, func(call ssa.CallInstruction) {
			common := call.Common()
			callee := calleeFunc(common)
			if callee == nil {
				return
			}
			sub, ok := summaries.of(callee)
			if !ok || !sub.RecordsEvents {
				return
			}
			if recv := namedTypeOf(siteRecv(common)); recv != nil && isAggregate(m, recv) {
				out[recv] = true
			}
			res := callee.Signature().Results()
			for i := range res.Len() {
				if n := namedTypeOf(res.At(i).Type()); n != nil && isAggregate(m, n) {
					out[n] = true
				}
			}
		})
		for _, anon := range f.AnonFuncs {
			visit(anon)
		}
	}
	visit(fn)
	return out
}

func savedAggregateNamed(m *project.Model, common *ssa.CallCommon) *types.Named {
	for _, arg := range common.Args {
		if isAggregate(m, arg.Type()) {
			return namedTypeOf(arg.Type())
		}
	}
	return nil
}

func returnsAggregateType(fn *ssa.Function, agg *types.Named) bool {
	res := fn.Signature.Results()
	for i := range res.Len() {
		if namedTypeOf(res.At(i).Type()) == agg {
			return true
		}
	}
	return false
}

var noLocalWriteInDo = Rule{
	ID:        "idempotency/no-local-write-in-do",
	Kind:      KindContract,
	GoDoc:     GoDoc{Package: project.ComponentsModule + "/idempotency", Symbol: "Do"},
	Checks:    "`idempotency.Do` and `idempotency.Guard.Execute` wrap non-transactional external calls; local aggregate `Save` writes run inside `idempotency.DoWithin` or `idempotency.Guard.ExecuteWithin`",
	Severity:  SeverityError,
	Mechanism: MechTx,
	Cost:      CostSSA,
	When:      []project.Capability{project.CapIdempotency},
	Scope:     ScopePackage,
	Analyzer: regionRule("idempotency/no-local-write-in-do", "Local aggregate writes use idempotency.DoWithin.", func(pass *analysis.Pass, _ *project.Model, r *txRegions) {
		rep := newReporter(pass)
		g := Guidance{
			Design: "Calling idempotency.Do detaches from the database transaction, so a Repository Save inside its callback commits separately from the idempotency completion record",
			Change: "Switch to idempotency.DoWithin or idempotency.Guard.ExecuteWithin so the aggregate write and completion snapshot commit atomically",
		}
		for _, fn := range r.SSA.SrcFuncs {
			eachCall(fn, func(call ssa.CallInstruction) {
				callee := calleeFunc(call.Common())
				if !isSymbol(callee, "idempotency.Do", "idempotency.Guard.Execute") {
					return
				}
				for _, arg := range call.Common().Args {
					for _, cb := range resolveFuncValues(arg) {
						reportSavesInDo(rep, r.SSA.Pkg, r.Summaries, cb.Fn, map[*ssa.Function]bool{}, g)
					}
				}
			})
		}
	}),
}

func reportSavesInDo(rep *reporter, pkg *ssa.Package, summaries *funcSummaries, fn *ssa.Function, seen map[*ssa.Function]bool, g Guidance) {
	if fn == nil || seen[fn] || !followsIn(pkg, fn) {
		return
	}
	seen[fn] = true
	eachCall(fn, func(call ssa.CallInstruction) {
		common := call.Common()
		if isRepositorySave(common) {
			rep.report(call.Pos(), siteName(common)+" runs inside an idempotency.Do callback", g)
			return
		}
		callee := calleeFunc(common)
		if callee != nil && callee.Pkg() != pkg.Pkg {
			if sub, ok := summaries.of(callee); ok && sub.Saves > 0 {
				rep.report(call.Pos(), callName(callee)+" saves an aggregate inside an idempotency.Do callback", g)
				return
			}
		}
		for _, target := range resolveCallTargets(call, pkg) {
			reportSavesInDo(rep, pkg, summaries, target.Fn, seen, g)
		}
	})
}

var joinTxInsideTx = Rule{
	ID:        "inbox/join-tx-inside-tx",
	Kind:      KindContract,
	GoDoc:     GoDoc{Package: project.ComponentsModule + "/message/inbox", Symbol: "Inbox.JoinTx"},
	Checks:    "`inbox.JoinTx` runs inside a transaction callback, and any write (`Save`, `Dispatch`, `DispatchAll` or `outbox.MarkDone`) that follows `JoinTx` in the enclosing callback runs behind a guard on the `duplicate` result",
	Severity:  SeverityError,
	Mechanism: MechTx,
	Cost:      CostSSA,
	When:      []project.Capability{project.CapInbox},
	Scope:     ScopePackage,
	Analyzer: regionRule("inbox/join-tx-inside-tx", "inbox.JoinTx joins an enclosing transaction and guards subsequent writes.", func(pass *analysis.Pass, _ *project.Model, r *txRegions) {
		rep := newReporter(pass)
		for _, fn := range r.SSA.SrcFuncs {
			eachCall(fn, func(call ssa.CallInstruction) {
				callee := calleeFunc(call.Common())
				if !isJoinTxCall(callee) {
					return
				}
				if forwardsCallbackParam(call.Common()) {
					return
				}
				if r.RegionOf(call) == nil {
					rep.report(call.Pos(), siteName(call.Common())+" runs outside a transaction callback", Guidance{
						Design: "JoinTx records the inbox entry on the caller's active transaction and returns ErrNoTransaction without one",
						Change: "Open Within around JoinTx, or use inbox.Inbox.Within when the inbox owns the transaction",
					})
					return
				}
				checkGuardedWritesAfterJoinTx(rep, call, r.Summaries)
			})
		}
	}),
}

func isJoinTxCall(callee *types.Func) bool {
	return isSymbol(callee, "inbox.Inbox.JoinTx") || (callee != nil && restated(callee) == txJoins)
}

func forwardsCallbackParam(common *ssa.CallCommon) bool {
	for i := len(common.Args) - 1; i >= 0; i-- {
		if sig, ok := common.Args[i].Type().Underlying().(*types.Signature); ok && sig.Params().Len() > 0 && isContext(sig.Params().At(0).Type()) {
			_, isParam := common.Args[i].(*ssa.Parameter)
			return isParam
		}
	}
	return false
}

func checkGuardedWritesAfterJoinTx(rep *reporter, call ssa.CallInstruction, summaries *funcSummaries) {
	dup := extractAt(call.Value(), 0)
	guardBranches := duplicateGuardBranches(dup)
	forwardReach(call, reachOption{
		stopOnBackEdge: true,
		kill: func(instr ssa.Instruction) bool {
			return guardBranches[instr]
		},
	}, func(instr ssa.Instruction) {
		c, ok := instr.(ssa.CallInstruction)
		if !ok {
			return
		}
		if !isTxWriteCall(c.Common(), summaries) {
			return
		}
		rep.report(c.Pos(), siteName(c.Common())+" runs after inbox.JoinTx without checking its duplicate result", Guidance{
			Design: "JoinTx returns duplicate=true on a redelivered message, so unguarded writes after it repeat on duplicates",
			Change: "Move the write inside JoinTx's callback, or return early when duplicate is true",
		})
	})
}

func extractAt(v ssa.Value, index int) ssa.Value {
	if v == nil || v.Referrers() == nil {
		return nil
	}
	for _, ref := range *v.Referrers() {
		if ex, ok := ref.(*ssa.Extract); ok && ex.Index == index {
			return ex
		}
	}
	return nil
}

func duplicateGuardBranches(dup ssa.Value) map[ssa.Instruction]bool {
	out := map[ssa.Instruction]bool{}
	if dup == nil || dup.Referrers() == nil {
		return out
	}
	var walk func(ssa.Value, map[ssa.Value]bool)
	walk = func(v ssa.Value, seen map[ssa.Value]bool) {
		if v == nil || seen[v] || v.Referrers() == nil {
			return
		}
		seen[v] = true
		for _, ref := range *v.Referrers() {
			switch ref := ref.(type) {
			case *ssa.If:
				out[ref] = true
			case *ssa.UnOp:
				if ref.Op == token.NOT {
					walk(ref, seen)
				}
			case *ssa.BinOp:
				walk(ref, seen)
			}
		}
	}
	walk(dup, map[ssa.Value]bool{})
	return out
}

func isTxWriteCall(common *ssa.CallCommon, summaries *funcSummaries) bool {
	if isRepositorySave(common) {
		return true
	}
	callee := calleeFunc(common)
	if isDispatch(callee) || isSymbol(callee, "outbox.MarkDone") {
		return true
	}
	if callee != nil {
		if sub, ok := summaries.of(callee); ok && (sub.Saves > 0 || sub.Dispatches || sub.MarksDone) {
			return true
		}
	}
	return false
}
