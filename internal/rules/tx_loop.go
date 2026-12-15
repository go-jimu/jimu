package rules

import (
	"strings"

	"golang.org/x/tools/go/analysis"
	"golang.org/x/tools/go/ssa"

	"github.com/go-jimu/jimu/internal/project"
)

const fanOutPrinciple = "work that commits once for each item runs from a durable record of the items left"

var noWithinInLoop = Rule{
	ID:        "tx/no-within-in-loop",
	Kind:      KindDesign,
	Checks:    "an application function opens each `Within`/`DoWithin` once per call: one opened in a loop counts as many, whether the loop holds it, reaches it through a function that opens one on the ctx it is given, in the package or in another, or hands it to other code as a function value, such as a worker pool's `Go`, a range over an iterator function is a loop, and a function value passed to a function that runs it once for each item, in the package or in another, is in that function's loop; an attempt that retries on a conflict is the callback of `retry.Do` or `retry.DoValue`, which counts once; items that each commit alone and that persisted state lists until they do are the work of `sweep.Each`, which counts once where it is called and whose due function reads the list; other items that each commit alone are a task enqueued for each, or a Domain Event for each dispatched in one transaction, and the task handler or must-run Event Handler of one item calls the use case that commits it; a transaction opened under `transaction.Detach(ctx)` lies outside the check; the diagnostic is at the statement in the loop, the open or the call to the function that opens it, so each function that loops over one helper is reported at its own call",
	Severity:  SeverityError,
	Mechanism: MechTx,
	Cost:      CostSSA,
	When:      []project.Capability{project.CapTransaction},
	Scope:     ScopePackage,
	Analyzer: regionRule("tx/no-within-in-loop", "A use case opens its transaction once.", func(pass *analysis.Pass, m *project.Model, r *txRegions) {
		if m.Role(pass.Pkg.Path()).Layer != project.LayerApplication {
			return
		}
		rep := newReporter(pass)
		for _, call := range memorySweeps(pass, r) {
			rep.report(call.Pos(), "sweep.Each opens a transaction for each item of a list its due function was handed in "+declaredIn(call.Parent()).Name(), Guidance{
				Design:    "The items exist only in the caller's memory, so a sweep that stops loses the ones it has left",
				Principle: fanOutPrinciple,
				Change:    "Read the items due in the due function, from a query whose result each item's commit shrinks; for the items of one request or one event, enqueue one task for each, or dispatch one Domain Event for each in the transaction of the change they follow from",
			})
		}
		for _, o := range repeatedOpens(pass, r, true) {
			if !o.Looped {
				continue
			}
			rep.report(o.Open.Pos(), callName(calleeFunc(o.Open.Common()))+" opens a transaction in a loop in "+o.In.Name(), Guidance{
				Design:    "The use case commits once for each turn, so it is a retry written by hand or a batch that loses the items it has yet to reach when it stops",
				Principle: fanOutPrinciple,
				Change:    "Run an attempt that retries on a conflict as the callback of retry.Do with retry.WithErrors; for items that each commit alone, run them with sweep.Each when persisted state lists the items left and each commit takes its item out of that list; otherwise enqueue one task for each and commit it in the use case its task handler calls, or, when the items follow from one aggregate's change, dispatch one Domain Event for each in that transaction and commit each in a must-run Event Handler",
			})
		}
	}),
}

// repeatedOpen is a statement of a function that opens a transaction again on one execution path.
type repeatedOpen struct {
	In     *ssa.Function
	Open   ssa.CallInstruction
	Looped bool
	Direct bool
}

// repeatedOpens returns, for each function of the package outside its tests, the statements in its body and its func literals that open a transaction again on a path: an open, or a call to a function of the package or of another that opens one; with handed, a function value a call hands to other code runs at that call.
func repeatedOpens(pass *analysis.Pass, r *txRegions, handed bool) []repeatedOpen {
	opens, follow, direct := openPaths(r, handed)
	each := newEachRuns(r.SSA.Pkg, r.Summaries)
	var out []repeatedOpen
	for _, fn := range r.SSA.SrcFuncs {
		if strings.HasSuffix(pass.Fset.Position(fn.Pos()).Filename, "_test.go") {
			continue
		}
		paths := unitPaths(fn, opens, follow)
		if handed {
			paths.turns = func(instr ssa.Instruction, handed *ssa.Function) bool {
				call, ok := instr.(ssa.CallInstruction)
				return ok && each.Hands(call, handed)
			}
		}
		for _, open := range paths.Repeats(fn) {
			out = append(out, repeatedOpen{In: declaredIn(fn), Open: open, Looped: paths.Looped(open), Direct: direct[fn]})
		}
	}
	return out
}

// openPaths returns the calls that open a transaction, the functions an instruction runs in place, and the functions that open one themselves; with handed, a function value a call hands to other code runs at that call.
func openPaths(r *txRegions, handed bool) (opens func(ssa.CallInstruction) bool, follow func(ssa.Instruction) []*ssa.Function, direct map[*ssa.Function]bool) {
	opened := map[ssa.CallInstruction]bool{}
	direct = map[*ssa.Function]bool{}
	for _, region := range r.Regions {
		if region.Kind == txOpens && firstCtx(region.Open.Common(), nil) != ctxDetached {
			opened[region.Open] = true
			direct[region.Open.Parent()] = true
		}
	}
	opens = func(call ssa.CallInstruction) bool {
		if opened[call] {
			return true
		}
		callee := calleeFunc(call.Common())
		if callee == nil || callee.Pkg() == r.SSA.Pkg.Pkg || firstCtx(call.Common(), nil) == ctxDetached {
			return false
		}
		sub, ok := r.Summaries.of(callee)
		return ok && opensTxOnCtx(sub, call.Common(), callee)
	}
	follow = func(instr ssa.Instruction) []*ssa.Function {
		call, ok := instr.(ssa.CallInstruction)
		if !ok || opens(call) {
			return nil
		}
		if kind, _ := txCallbacks(call); kind != 0 {
			return nil
		}
		found := append(retryCallbacks(call), sweepCallbacks(call)...)
		for _, t := range resolveCallTargets(call, r.SSA.Pkg) {
			found = append(found, t.Fn)
		}
		if handed {
			for _, arg := range call.Common().Args {
				for _, rf := range resolveFuncValues(arg) {
					found = append(found, rf.Fn)
				}
			}
		}
		return found
	}
	return opens, follow, direct
}

// sweepCallbacks returns the functions sweep.Each runs when call is one: a sweep counts once where it is called.
func sweepCallbacks(call ssa.CallInstruction) []*ssa.Function {
	if !isSymbol(calleeFunc(call.Common()), "sweep.Each") {
		return nil
	}
	var out []*ssa.Function
	for _, arg := range call.Common().Args {
		for _, rf := range resolveFuncValues(arg) {
			out = append(out, rf.Fn)
		}
	}
	return out
}

// memorySweeps returns the sweep.Each calls outside tests whose work opens a transaction and whose due function calls nothing, so it lists items its caller holds.
func memorySweeps(pass *analysis.Pass, r *txRegions) []ssa.CallInstruction {
	opens, follow, _ := openPaths(r, true)
	reach := newPathCounter(opens, follow)
	var out []ssa.CallInstruction
	for _, fn := range r.SSA.SrcFuncs {
		if strings.HasSuffix(pass.Fset.Position(fn.Pos()).Filename, "_test.go") {
			continue
		}
		eachCall(fn, func(call ssa.CallInstruction) {
			args := call.Common().Args
			if !isSymbol(calleeFunc(call.Common()), "sweep.Each") || len(args) < 3 {
				return
			}
			due := resolveFuncValues(args[1])
			reads := len(due) == 0
			for _, rf := range due {
				eachCall(rf.Fn, func(inner ssa.CallInstruction) {
					if _, builtin := inner.Common().Value.(*ssa.Builtin); !builtin {
						reads = true
					}
				})
			}
			if reads {
				return
			}
			for _, rf := range resolveFuncValues(args[2]) {
				if reach.Reaches(rf.Fn) {
					out = append(out, call)
					return
				}
			}
		})
	}
	return out
}

// retryCallbacks returns the functions retry.Do or retry.DoValue runs when call is one: an attempt runs in place, once on the path that commits.
func retryCallbacks(call ssa.CallInstruction) []*ssa.Function {
	if !isSymbol(calleeFunc(call.Common()), "retry.Do", "retry.DoValue") {
		return nil
	}
	var out []*ssa.Function
	for _, arg := range call.Common().Args {
		for _, rf := range resolveFuncValues(arg) {
			out = append(out, rf.Fn)
		}
	}
	return out
}
