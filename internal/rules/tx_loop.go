package rules

import (
	"go/ast"
	"go/token"
	"go/types"
	"strings"

	"golang.org/x/tools/go/ast/astutil"

	"golang.org/x/tools/go/analysis"
	"golang.org/x/tools/go/ssa"

	"github.com/go-jimu/jimu/internal/project"
)

const fanOutPrinciple = "work that commits once for each item runs from a durable record of the items left"

var noWithinInLoop = Rule{
	ID:        "tx/no-within-in-loop",
	Kind:      KindDesign,
	Checks:    "an application function opens each `Within`/`DoWithin` once per call: one opened in a loop counts as many, whether the loop holds it, reaches it through a function that opens one on the ctx it is given, in the package or in another, or hands it to other code as a function value, such as a worker pool's `Go`, a range over an iterator function is a loop, and a function value passed to a function that runs it once for each item, in the package or in another, is in that function's loop; an attempt that retries on a conflict is the callback of `retry.Do` or `retry.DoValue`, which counts once; items that each commit alone and that persisted state lists until they do are a `range` over what a call that takes the ctx returned in the same function, which lies outside the check; other items that each commit alone are a task enqueued for each, or a Domain Event for each dispatched in one transaction, and the task handler or must-run Event Handler of one item calls the use case that commits it; a transaction opened under `transaction.Detach(ctx)` lies outside the check; the diagnostic is at the statement in the loop, the open or the call to the function that opens it, so each function that loops over one helper is reported at its own call",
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
		for _, o := range repeatedOpens(pass, r, true) {
			if !o.Looped || listedLoop(pass, o.Open.Pos()) {
				continue
			}
			rep.report(o.Open.Pos(), callName(calleeFunc(o.Open.Common()))+" opens a transaction in a loop in "+o.In.Name(), Guidance{
				Design:    "The use case commits once for each turn, so it is a retry written by hand or a batch that loses the items it has yet to reach when it stops",
				Principle: fanOutPrinciple,
				Change:    "Run an attempt that retries on a conflict as the callback of retry.Do with retry.WithErrors; for items that each commit alone, range over what a query on ctx lists when persisted state lists the items left and each commit takes its item out of that list; otherwise enqueue one task for each and commit it in the use case its task handler calls, or, when the items follow from one aggregate's change, dispatch one Domain Event for each in that transaction and commit each in a must-run Event Handler",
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
		found := retryCallbacks(call)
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

// listedLoop reports whether the innermost loop around pos ranges over what a call that takes a context returned in the same function: the items a query lists.
func listedLoop(pass *analysis.Pass, pos token.Pos) bool {
	for _, file := range pass.Files {
		if pos < file.FileStart || pos >= file.FileEnd {
			continue
		}
		path, _ := astutil.PathEnclosingInterval(file, pos, pos)
		var loop *ast.RangeStmt
		for _, n := range path {
			switch n := n.(type) {
			case *ast.ForStmt:
				if loop == nil && n.Body.Pos() <= pos && pos < n.Body.End() {
					return false
				}
			case *ast.RangeStmt:
				if loop == nil && n.Body.Pos() <= pos && pos < n.Body.End() {
					loop = n
				}
			case *ast.FuncDecl:
				return loop != nil && n.Body != nil && listedBy(pass.TypesInfo, n.Body, loop.X)
			}
		}
	}
	return false
}

// listedBy reports whether x is a call that takes a context, or a variable that body assigns only from such calls.
func listedBy(info *types.Info, body *ast.BlockStmt, x ast.Expr) bool {
	x = ast.Unparen(x)
	if takesContext(info, x) {
		return true
	}
	id, ok := x.(*ast.Ident)
	if !ok || info.ObjectOf(id) == nil {
		return false
	}
	obj := info.ObjectOf(id)
	listed, other := false, false
	ast.Inspect(body, func(n ast.Node) bool {
		assign, ok := n.(*ast.AssignStmt)
		if !ok {
			return true
		}
		for _, lhs := range assign.Lhs {
			if l, ok := lhs.(*ast.Ident); !ok || info.ObjectOf(l) != obj {
				continue
			}
			if len(assign.Rhs) == 1 && takesContext(info, ast.Unparen(assign.Rhs[0])) {
				listed = true
			} else {
				other = true
			}
		}
		return true
	})
	return listed && !other
}

// takesContext reports whether x is a call with a context.Context among its arguments.
func takesContext(info *types.Info, x ast.Expr) bool {
	call, ok := x.(*ast.CallExpr)
	if !ok {
		return false
	}
	for _, arg := range call.Args {
		if t := info.TypeOf(arg); t != nil && isContext(t) {
			return true
		}
	}
	return false
}
