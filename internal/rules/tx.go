package rules

import (
	"go/token"
	"go/types"
	"strings"

	"golang.org/x/tools/go/analysis"
	"golang.org/x/tools/go/ssa"

	"github.com/go-jimu/jimu/internal/project"
)

// regionCheck inspects the package's transaction regions and reports through pass.
type regionCheck func(pass *analysis.Pass, m *project.Model, r *txRegions)

func regionRule(id, doc string, check regionCheck) func(*project.Model) *analysis.Analyzer {
	return func(m *project.Model) *analysis.Analyzer {
		return &analysis.Analyzer{
			Name:     analyzerName(id),
			Doc:      doc,
			Requires: []*analysis.Analyzer{txRegionAnalyzer, funcSummaryAnalyzer(m)},
			Run: func(pass *analysis.Pass) (any, error) {
				if isTestSupport(pass.Pkg) {
					return nil, nil
				}
				regions, ok := pass.ResultOf[txRegionAnalyzer].(*txRegions)
				if !ok || regions == nil {
					return nil, nil
				}
				scoped := *regions
				scoped.Summaries = summariesOf(pass, m)
				check(pass, m, &scoped)
				return nil, nil
			},
		}
	}
}

// reporter reports each position once per rule.
type reporter struct {
	pass *analysis.Pass
	done map[token.Pos]bool
}

func newReporter(pass *analysis.Pass) *reporter {
	return &reporter{pass: pass, done: map[token.Pos]bool{}}
}

func (r *reporter) report(pos token.Pos, found string, g Guidance) {
	if r.done[pos] || !pos.IsValid() || strings.HasSuffix(r.pass.Fset.Position(pos).Filename, "_test.go") {
		return
	}
	r.done[pos] = true
	r.pass.Reportf(pos, "%s", Message(found, g))
}

func callName(f *types.Func) string {
	if f == nil {
		return "the call"
	}
	s := objectSymbol(f)
	pkg := f.Pkg().Name()
	return pkg + "." + s.Name
}

const txPrinciple = "one use case commits one aggregate in one transaction"

var noNestedWithin = Rule{
	ID:        "tx/no-nested-within",
	Kind:      KindDesign,
	Checks:    "a use case opens one `Within`/`DoWithin` per execution path, alone and inside another transaction callback, also through a function of another package that opens one on the ctx it is given; an attempt that retries on a conflict is the callback of `retry.Do` or `retry.DoValue`, which counts once; work that commits on its own runs under `transaction.Detach(ctx)`, at the call or in the function that opens its transaction; a transaction opened in a loop is `tx/no-within-in-loop`'s; the diagnostic is at the statement of the function that nests or repeats the transaction, the open or the call to the function that opens it, so each use case that reaches one helper is reported at its own call",
	Severity:  SeverityError,
	Mechanism: MechTx,
	Cost:      CostSSA,
	When:      []project.Capability{project.CapTransaction},
	Scope:     ScopePackage,
	Analyzer: regionRule("tx/no-nested-within", "A use case opens one transaction.", func(pass *analysis.Pass, _ *project.Model, r *txRegions) {
		rep := newReporter(pass)
		nested := func(via ssa.CallInstruction) {
			rep.report(via.Pos(), callName(calleeFunc(via.Common()))+" opens a transaction inside another transaction callback", Guidance{
				Design:    "The use case nests a second unit of work in the first, so what commits together is unclear",
				Principle: txPrinciple,
				Change:    "Fold the writes into the outer callback, or run work that commits on its own under transaction.Detach(ctx)",
			})
		}
		for _, region := range r.All {
			for _, c := range region.Inner {
				nested(c.Via)
			}
		}
		for _, region := range r.Regions {
			for _, c := range region.Calls {
				if c.Ctx == ctxDetached || c.Callee == nil || c.Callee.Pkg() == r.SSA.Pkg.Pkg {
					continue
				}
				if sub, ok := r.Summaries.of(c.Callee); ok && opensTxOnCtx(sub, c.Site.Common(), c.Callee) {
					nested(c.Via)
				}
			}
		}
		for _, o := range repeatedOpens(pass, r, false) {
			if o.Looped || !o.Direct {
				continue
			}
			rep.report(o.Open.Pos(), callName(calleeFunc(o.Open.Common()))+" opens a second transaction in "+o.In.Name(), Guidance{
				Design:    "The function holds two units of work, so it is two use cases or one aggregate split across transactions",
				Principle: txPrinciple,
				Change:    "Merge the writes into the first callback, or split the use case so each one commits one aggregate",
			})
		}
	}),
}

func runsBefore(a, b ssa.Instruction) bool {
	if a.Block() == b.Block() {
		for _, instr := range a.Block().Instrs {
			if instr == a {
				return true
			}
			if instr == b {
				return false
			}
		}
	}
	return reaches(a.Block().Succs, b.Block())
}

var singleAggregatePerWithin = Rule{
	ID:        "tx/single-aggregate-per-within",
	Kind:      KindDesign,
	Checks:    "each `Within` saves one aggregate: every execution path through the callback, same-package helpers included, runs at most one Repository write, and a write in a loop, in a helper called in a loop, or of a slice of aggregates, such as `SaveAll(ctx, orders)`, counts as many; a Repository write is `Save`, or a method of a Repository declared in `domain` that returns only an `error` and takes, after its ctx, the aggregate by pointer or an ID, such as `Delete(ctx, order)` or `Remove(ctx, id)`; a method that takes a value, such as `Append(ctx, entry)`, records a fact beside the aggregate and lies outside the check; the diagnostic is at the statement that writes again, the write or the call to the function that writes, so each transaction that reaches one helper is reported at its own call",
	Severity:  SeverityError,
	Mechanism: MechTx,
	Cost:      CostSSA,
	When:      []project.Capability{project.CapTransaction},
	Scope:     ScopePackage,
	Analyzer: regionRule("tx/single-aggregate-per-within", "A transaction saves one aggregate.", func(pass *analysis.Pass, m *project.Model, r *txRegions) {
		rep := newReporter(pass)
		g := Guidance{
			Design:    "The transaction spans several aggregates, so the consistency boundary between them is missing",
			Principle: txPrinciple + ", and other aggregates follow through Domain Events",
			Change:    "Change the other aggregates in a must-run Event Handler reacting to the first aggregate's event; when the course between them can stop or be refused half way, make it an aggregate of its own that holds its state; when one rule binds them at every moment, give that rule one aggregate that holds what it reads and writes",
		}
		list := Guidance{
			Design:    "The transaction spans every aggregate of a list, so one that is refused or in conflict undoes the others",
			Principle: txPrinciple + ", and " + fanOutPrinciple,
			Change:    "Commit each item in a use case of its own, run from what a query lists when persisted state lists the items left, or from a task or a Domain Event for each; when the list holds as a whole, make the batch an aggregate that holds its items",
		}
		for _, region := range r.Regions {
			for _, c := range region.Calls {
				if writesSeveral(m, c.Site.Common()) {
					rep.report(c.Site.Pos(), siteName(c.Site.Common())+" writes several aggregates inside the transaction", list)
				}
				if c.Callee != nil && c.Callee.Pkg() != r.SSA.Pkg.Pkg {
					if sub, ok := r.Summaries.of(c.Callee); ok && sub.Writes >= 2 {
						rep.report(c.Site.Pos(), "a second Repository write runs on the same path of the transaction", g)
					}
				}
			}
			counted, follow := writesCounted(m, r.SSA.Pkg.Pkg, r.Summaries), regionInline(r.SSA.Pkg)
			for _, root := range regionRoots(region) {
				writes := unitPaths(root, counted, follow)
				for _, write := range writes.Repeats(root) {
					if writes.Looped(write) {
						rep.report(write.Pos(), "a Repository write runs in a loop inside the transaction", list)
						continue
					}
					rep.report(write.Pos(), "a second Repository write runs on the same path of the transaction", g)
				}
			}
		}
	}),
}

// regionRoots returns the functions whose paths a region counts apart: its callbacks, then each declared function of the package it reaches outside the ones that hold a callback.
func regionRoots(region *txRegion) []*ssa.Function {
	roots := append([]*ssa.Function(nil), region.Callbacks...)
	seen := map[*ssa.Function]bool{}
	for _, cb := range region.Callbacks {
		seen[declaredIn(cb)] = true
	}
	for _, c := range region.Calls {
		if unit := declaredIn(c.Site.Parent()); !seen[unit] {
			seen[unit] = true
			roots = append(roots, unit)
		}
	}
	return roots
}

func regionInline(pkg *ssa.Package) func(ssa.Instruction) []*ssa.Function {
	return func(instr ssa.Instruction) []*ssa.Function {
		call, ok := instr.(ssa.CallInstruction)
		if !ok {
			return nil
		}
		if kind, cbs := txCallbacks(call); kind != 0 {
			if len(cbs) == 0 || firstCtx(call.Common(), nil) == ctxDetached {
				return nil
			}
			var out []*ssa.Function
			for _, cb := range cbs {
				out = append(out, cb.Fn)
			}
			return out
		}
		out := retryCallbacks(call)
		for _, t := range resolveCallTargets(call, pkg) {
			out = append(out, t.Fn)
		}
		return out
	}
}

var noBackgroundCtxInWithin = Rule{
	ID:        "tx/no-background-ctx-in-within",
	Kind:      KindContract,
	GoDoc:     GoDoc{Package: project.ComponentsModule + "/transaction"},
	Checks:    "inside a transaction callback, the same-package functions and func literals it calls included, repositories and dispatchers get the callback's ctx or a ctx derived from it; func literals handed to other functions lie outside the check",
	Severity:  SeverityError,
	Mechanism: MechTx,
	Cost:      CostSSA,
	When:      []project.Capability{project.CapTransaction},
	Scope:     ScopePackage,
	Analyzer: regionRule("tx/no-background-ctx-in-within", "Transaction callbacks pass their own ctx on.", func(pass *analysis.Pass, _ *project.Model, r *txRegions) {
		rep := newReporter(pass)
		for _, region := range r.Regions {
			for _, c := range region.Calls {
				takes := takesTxCtx(c.Site.Common())
				if !takes && c.Callee != nil && c.Callee.Pkg() != r.SSA.Pkg.Pkg {
					if sub, ok := r.Summaries.of(c.Callee); ok && sub.TxCtxParams != 0 {
						takes = true
					}
				}
				if !takes || (c.Ctx != ctxBackground && c.Ctx != ctxOther) {
					continue
				}
				found := siteName(c.Site.Common()) + " inside a transaction callback gets a ctx from outside the callback"
				if c.Ctx == ctxBackground {
					found = siteName(c.Site.Common()) + " inside a transaction callback gets context.Background() or TODO()"
				}
				rep.report(c.Site.Pos(), found, Guidance{
					Design: "A ctx from outside the callback lies outside the transaction, so the call runs on the connection pool and its write commits even when the transaction rolls back",
					Change: "Pass the callback's ctx parameter",
				})
			}
		}
	}),
}

func takesTxCtx(common *ssa.CallCommon) bool {
	f := calleeFunc(common)
	if f == nil {
		return false
	}
	return isRepositoryType(siteRecv(common)) || isDispatch(f) || isSymbol(f, "outbox.MarkDone", "inbox.Inbox.JoinTx")
}

var noExternalIOInWithin = Rule{
	ID:        "tx/no-external-io-in-within",
	Kind:      KindDesign,
	Checks:    "`Within`/`DoWithin` callbacks call Repositories, also through an interface that embeds one, transaction participants, which are `Dispatch` and `DispatchAll` (also as an interface method with the name and signature of `event.Dispatcher`'s), `outbox.MarkDone`, `inbox.JoinTx` (also behind an interface restating it) and idempotency, and domain code, Ports the context's `domain` package implements included, generic types among them; other Domain and Application Ports, named by the interface the call is made on, and `task.Enqueuer.Enqueue` run before the transaction or after commit",
	Severity:  SeverityError,
	Mechanism: MechTx,
	Cost:      CostSSA,
	When:      []project.Capability{project.CapTransaction},
	Scope:     ScopePackage,
	Analyzer: regionRule("tx/no-external-io-in-within", "Transaction callbacks hold the work that commits together.", func(pass *analysis.Pass, m *project.Model, r *txRegions) {
		rep := newReporter(pass)
		for _, region := range r.Regions {
			for _, c := range region.Calls {
				switch {
				case isSymbol(c.Callee, "task.Enqueuer.Enqueue"):
					rep.report(c.Site.Pos(), callName(c.Callee)+" runs inside a transaction callback", Guidance{
						Design:    "The task queue receives the task before the transaction commits, so a rollback leaves the task queued for a change the database discarded",
						Principle: externalIOPrinciple,
						Change:    "Raise a Domain Event in the transaction and enqueue the task from a must-run Event Handler after commit",
					})
				case joinsTransaction(c.Site), isRepositoryType(recvType(c.Callee)), isDispatch(c.Callee):
				case isOutboundPort(m, pass.Pkg, siteRecv(c.Site.Common())):
					rep.report(c.Site.Pos(), "the Port call "+siteName(c.Site.Common())+" runs inside a transaction callback", Guidance{
						Design:    "The transaction waits on a system outside its rollback, so a side effect sits inside the unit of work",
						Principle: externalIOPrinciple,
						Change:    "Call the Port before Within and pass its answer to the domain command, or call it after commit from a must-run Event Handler; a Port that writes in this transaction is a Repository and carries the Repository suffix, and the events of the aggregate go through event.Dispatcher as it is",
					})
				case c.Callee != nil && c.Callee.Pkg() != r.SSA.Pkg.Pkg:
					if sub, ok := r.Summaries.of(c.Callee); ok && sub.CallsExternalIO {
						rep.report(c.Site.Pos(), callName(c.Callee)+" runs external IO inside a transaction callback", Guidance{
							Design:    "The transaction waits on a system outside its rollback, so a side effect sits inside the unit of work",
							Principle: externalIOPrinciple,
							Change:    "Run the external call before Within and pass its answer to the domain command, or run it after commit from a must-run Event Handler",
						})
					}
				}
			}
		}
	}),
}

func joinsTransaction(site ssa.CallInstruction) bool {
	kind, _ := txCallbacks(site)
	return kind != 0
}

const externalIOPrinciple = "a transaction callback holds the work that commits together, and other systems are called before it or after commit"

func isOutboundPort(m *project.Model, from *types.Package, recv types.Type) bool {
	n := namedTypeOf(recv)
	if n == nil || n.Obj().Pkg() == nil || !types.IsInterface(n) || isRepositoryType(n) {
		return false
	}
	role := m.Role(n.Obj().Pkg().Path())
	if role.Area != project.AreaBusiness || (role.Layer != project.LayerDomain && role.Layer != project.LayerApplication) {
		return false
	}
	iface, _ := n.Underlying().(*types.Interface)
	for _, pkg := range contextDomains(m, role.Context, n.Obj().Pkg(), from) {
		if implementsIn(pkg, iface) {
			return false
		}
	}
	return true
}

func contextDomains(m *project.Model, context string, pkgs ...*types.Package) []*types.Package {
	seen := map[*types.Package]bool{}
	var out []*types.Package
	for _, pkg := range pkgs {
		for _, p := range append([]*types.Package{pkg}, pkg.Imports()...) {
			role := m.Role(p.Path())
			if !seen[p] && role.Area == project.AreaBusiness && role.Context == context && role.Layer == project.LayerDomain {
				seen[p] = true
				out = append(out, p)
			}
		}
	}
	return out
}

func implementsIn(pkg *types.Package, iface *types.Interface) bool {
	scope := pkg.Scope()
	for _, name := range scope.Names() {
		tn, ok := scope.Lookup(name).(*types.TypeName)
		if !ok {
			continue
		}
		n, named := tn.Type().(*types.Named)
		if !named || types.IsInterface(n) {
			continue
		}
		if n.TypeParams().Len() > 0 && genericImplements(n, iface) || types.Implements(n, iface) || types.Implements(types.NewPointer(n), iface) {
			return true
		}
	}
	return false
}

// genericImplements reports whether some instantiation of the generic type n can have iface's methods, a type parameter matching any type.
func genericImplements(n *types.Named, iface *types.Interface) bool {
	for m := range iface.Methods() {
		obj, _, _ := types.LookupFieldOrMethod(types.NewPointer(n), false, m.Pkg(), m.Name())
		f, ok := obj.(*types.Func)
		if !ok || !sameShape(f.Signature().Params(), m.Signature().Params()) || !sameShape(f.Signature().Results(), m.Signature().Results()) {
			return false
		}
	}
	return true
}

func sameShape(got, want *types.Tuple) bool {
	if got.Len() != want.Len() {
		return false
	}
	for i := range got.Len() {
		if !types.Identical(got.At(i).Type(), want.At(i).Type()) && !mentionsTypeParam(got.At(i).Type()) {
			return false
		}
	}
	return true
}

func mentionsTypeParam(t types.Type) bool {
	switch t := t.(type) {
	case *types.TypeParam:
		return true
	case *types.Pointer:
		return mentionsTypeParam(t.Elem())
	case *types.Slice:
		return mentionsTypeParam(t.Elem())
	case *types.Array:
		return mentionsTypeParam(t.Elem())
	case *types.Chan:
		return mentionsTypeParam(t.Elem())
	case *types.Map:
		return mentionsTypeParam(t.Key()) || mentionsTypeParam(t.Elem())
	case *types.Named:
		for arg := range t.TypeArgs().Types() {
			if mentionsTypeParam(arg) {
				return true
			}
		}
	}
	return false
}
