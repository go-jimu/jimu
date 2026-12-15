package rules

import (
	"strings"

	"golang.org/x/tools/go/analysis"
	"golang.org/x/tools/go/ssa"

	"github.com/go-jimu/jimu/internal/project"
)

var noWithinInLoop = Rule{
	ID:        "tx/no-within-in-loop",
	Kind:      KindDesign,
	Checks:    "an application function opens each `Within`/`DoWithin` once per call: one opened in a loop counts as many, whether the loop holds it or reaches it through a function that opens one on the ctx it is given, in the package or in another; an attempt that retries on a conflict is the callback of `retry.Do` or `retry.DoValue`, which counts once; a loop over items that each commit alone belongs to the caller of the use case, in transport, such as a task handler, or to the handlers of the events one transaction dispatches; a transaction opened under `transaction.Detach(ctx)` lies outside the check",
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
		for _, o := range repeatedOpens(pass, r) {
			if !o.Looped {
				continue
			}
			rep.report(o.Open.Pos(), callName(calleeFunc(o.Open.Common()))+" opens a transaction in a loop in "+o.In.Name(), Guidance{
				Design:    "The use case commits once for each turn, so it is a retry written by hand or a batch whose items are use cases of their own",
				Principle: txPrinciple,
				Change:    "Run an attempt that retries on a conflict as the callback of retry.Do with retry.WithErrors; move a loop over items to the transport handler or task handler that calls the use case once for each item, or dispatch one Domain Event for each item and commit each in a must-run Event Handler",
			})
		}
	}),
}

// repeatedOpen is a transaction a function opens again on one execution path.
type repeatedOpen struct {
	In     *ssa.Function
	Open   ssa.CallInstruction
	Looped bool
	Direct bool
}

// repeatedOpens returns the transactions each function of the package outside its tests opens more than once on a path, following calls in the package and the summaries of other packages.
func repeatedOpens(pass *analysis.Pass, r *txRegions) []repeatedOpen {
	opened := map[ssa.CallInstruction]bool{}
	direct := map[*ssa.Function]bool{}
	for _, region := range r.Regions {
		if region.Kind == txOpens && firstCtx(region.Open.Common(), nil) != ctxDetached {
			opened[region.Open] = true
			direct[region.Open.Parent()] = true
		}
	}
	counted := func(call ssa.CallInstruction) bool {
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
	var out []repeatedOpen
	for _, fn := range r.SSA.SrcFuncs {
		if strings.HasSuffix(pass.Fset.Position(fn.Pos()).Filename, "_test.go") {
			continue
		}
		opens := newPathCounter(counted, func(instr ssa.Instruction) []*ssa.Function {
			call, ok := instr.(ssa.CallInstruction)
			if !ok || counted(call) {
				return nil
			}
			if kind, _ := txCallbacks(call); kind != 0 {
				return nil
			}
			found := retryCallbacks(call)
			for _, t := range resolveCallTargets(call, r.SSA.Pkg) {
				found = append(found, t.Fn)
			}
			return found
		})
		for _, open := range opens.Repeats(fn) {
			out = append(out, repeatedOpen{In: fn, Open: open, Looped: opens.Looped(open), Direct: direct[fn]})
		}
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
