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
			Requires: []*analysis.Analyzer{txRegionAnalyzer},
			Run: func(pass *analysis.Pass) (any, error) {
				regions, ok := pass.ResultOf[txRegionAnalyzer].(*txRegions)
				if !ok || regions == nil {
					return nil, nil
				}
				check(pass, m, regions)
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
	Checks:    "a use case opens one `Within`/`DoWithin` per execution path (a loop that continues after commit counts as many); work that commits on its own runs under `transaction.Detach(ctx)`",
	Severity:  SeverityError,
	Mechanism: MechTx,
	Cost:      CostSSA,
	When:      []project.Capability{project.CapTransaction},
	Scope:     ScopePackage,
	Analyzer: regionRule("tx/no-nested-within", "A use case opens one transaction.", func(pass *analysis.Pass, _ *project.Model, r *txRegions) {
		rep := newReporter(pass)
		for _, region := range r.All {
			if region.Nested && region.Kind == txOpens {
				rep.report(region.Open.Pos(), callName(calleeFunc(region.Open.Common()))+" opens a transaction inside another transaction callback", Guidance{
					Design:    "The use case nests a second unit of work in the first, so what commits together is unclear",
					Principle: txPrinciple,
					Change:    "Fold the writes into the outer callback, or run work that commits on its own under transaction.Detach(ctx)",
				})
			}
		}
		for _, region := range r.Regions {
			for _, c := range region.Calls {
				if c.Ctx == ctxDetached || c.Callee == nil || c.Callee.Pkg() == r.SSA.Pkg.Pkg {
					continue
				}
				if sub, ok := r.Summaries.of(c.Callee); ok && sub.OpensTx {
					rep.report(c.Site.Pos(), callName(c.Callee)+" opens a transaction inside another transaction callback", Guidance{
						Design:    "The use case nests a second unit of work in the first, so what commits together is unclear",
						Principle: txPrinciple,
						Change:    "Fold the writes into the outer callback, or run work that commits on its own under transaction.Detach(ctx)",
					})
				}
			}
		}
		reportRepeatedOpens(rep, r)
	}),
}

func reportRepeatedOpens(rep *reporter, r *txRegions) {
	topOpens := map[ssa.CallInstruction]bool{}
	fns := map[*ssa.Function]bool{}
	for _, region := range r.Regions {
		if region.Kind == txOpens && firstCtx(region.Open.Common(), nil) != ctxDetached {
			topOpens[region.Open] = true
			fns[region.Open.Parent()] = true
		}
	}
	for _, fn := range r.SSA.SrcFuncs {
		if !fns[fn] {
			continue
		}
		opens := newPathCounter(func(call ssa.CallInstruction) bool {
			return topOpens[call]
		}, func(instr ssa.Instruction) []*ssa.Function {
			call, ok := instr.(ssa.CallInstruction)
			if !ok || topOpens[call] {
				return nil
			}
			if kind, _ := txCallbacks(call); kind != 0 {
				return nil
			}
			var out []*ssa.Function
			for _, t := range resolveCallTargets(call, r.SSA.Pkg) {
				out = append(out, t.Fn)
			}
			return out
		})
		for _, open := range opens.Repeats(fn) {
			if opens.Looped(open) && isRetryOpen(open) {
				continue
			}
			found := callName(calleeFunc(open.Common())) + " opens a second transaction in " + fn.Name()
			if opens.Looped(open) {
				found = callName(calleeFunc(open.Common())) + " opens a transaction in a loop in " + fn.Name()
			}
			rep.report(open.Pos(), found, Guidance{
				Design:    "The function holds two units of work, so it is two use cases or one aggregate split across transactions",
				Principle: txPrinciple,
				Change:    "Merge the writes into the first callback, or split the use case so each one commits one aggregate",
			})
		}
	}
}

func isRetryOpen(open ssa.CallInstruction) bool {
	errVal := openErrValue(open)
	if errVal == nil || errVal.Referrers() == nil {
		return false
	}
	for _, ref := range *errVal.Referrers() {
		switch ref := ref.(type) {
		case *ssa.BinOp:
			if !isNilConst(ref.X) && !isNilConst(ref.Y) {
				continue
			}
			for _, use := range *ref.Referrers() {
				br, ok := use.(*ssa.If)
				if !ok || len(br.Block().Succs) < 2 {
					continue
				}
				nilSucc := br.Block().Succs[0]
				if ref.Op == token.NEQ {
					nilSucc = br.Block().Succs[1]
				}
				if !reaches([]*ssa.BasicBlock{nilSucc}, open.Block()) {
					return true
				}
			}
		case *ssa.Call:
			callee := calleeFunc(&ref.Call)
			if callee == nil || callee.Pkg() == nil || callee.Pkg().Path() != "errors" || callee.Name() != "Is" {
				continue
			}
			for _, use := range *ref.Referrers() {
				br, ok := use.(*ssa.If)
				if ok && len(br.Block().Succs) >= 2 && !reaches([]*ssa.BasicBlock{br.Block().Succs[1]}, open.Block()) {
					return true
				}
			}
		}
	}
	return false
}

func openErrValue(open ssa.CallInstruction) ssa.Value {
	v := open.Value()
	if v == nil {
		return nil
	}
	if isErrorType(v.Type()) {
		return v
	}
	if v.Referrers() == nil {
		return nil
	}
	for _, ref := range *v.Referrers() {
		if ex, ok := ref.(*ssa.Extract); ok && isErrorType(ex.Type()) {
			return ex
		}
	}
	return nil
}

func isNilConst(v ssa.Value) bool {
	c, ok := v.(*ssa.Const)
	return ok && c.IsNil()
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
	Checks:    "each `Within` saves one aggregate: every execution path through the callback, same-package helpers included, runs at most one `Save` called on a Repository, and a `Save` in a loop, or in a helper called in a loop, counts as many",
	Severity:  SeverityError,
	Mechanism: MechTx,
	Cost:      CostSSA,
	When:      []project.Capability{project.CapTransaction},
	Scope:     ScopePackage,
	Analyzer: regionRule("tx/single-aggregate-per-within", "A transaction saves one aggregate.", func(pass *analysis.Pass, _ *project.Model, r *txRegions) {
		rep := newReporter(pass)
		g := Guidance{
			Design:    "The transaction spans several aggregates, so the consistency boundary between them is missing",
			Principle: txPrinciple + ", and other aggregates follow through Domain Events",
			Change:    "Save the other aggregates from a must-run Event Handler reacting to the first aggregate's event, or redraw the aggregate when they must change atomically",
		}
		for _, region := range r.Regions {
			for _, c := range region.Calls {
				if c.Callee != nil && c.Callee.Pkg() != r.SSA.Pkg.Pkg {
					if sub, ok := r.Summaries.of(c.Callee); ok && sub.Saves >= 2 {
						rep.report(c.Site.Pos(), "a second Repository Save runs on the same path of the transaction", g)
					}
				}
			}
			saves := newPathCounter(func(call ssa.CallInstruction) bool {
				if isRepositorySave(call.Common()) {
					return true
				}
				callee := calleeFunc(call.Common())
				if callee != nil && callee.Pkg() != r.SSA.Pkg.Pkg {
					if sub, ok := r.Summaries.of(callee); ok && sub.Saves >= 1 {
						return true
					}
				}
				return false
			}, regionInline(r.SSA.Pkg))
			for _, cb := range region.Callbacks {
				for _, save := range saves.Repeats(cb) {
					found := "a second Repository Save runs on the same path of the transaction"
					if saves.Looped(save) {
						found = "Repository Save runs in a loop inside the transaction"
					}
					rep.report(save.Pos(), found, g)
				}
			}
		}
	}),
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
		var out []*ssa.Function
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
