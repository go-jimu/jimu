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
	Checks:    "a use case opens one `Within`/`DoWithin`; work that commits on its own runs under `transaction.Detach(ctx)`",
	Severity:  SeverityError,
	Stage:     StageExperimental,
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
		for _, open := range sequentialOpens(r) {
			rep.report(open.Pos(), callName(calleeFunc(open.Common()))+" opens a second transaction in "+open.Parent().Name(), Guidance{
				Design:    "The function holds two units of work, so it is two use cases or one aggregate split across transactions",
				Principle: txPrinciple,
				Change:    "Merge the writes into the first callback, or split the use case so each one commits one aggregate",
			})
		}
	}),
}

func sequentialOpens(r *txRegions) []ssa.CallInstruction {
	byFn := map[*ssa.Function][]ssa.CallInstruction{}
	for _, region := range r.Regions {
		if region.Kind == txOpens && firstCtx(region.Open.Common(), nil) != ctxDetached {
			fn := region.Open.Parent()
			byFn[fn] = append(byFn[fn], region.Open)
		}
	}
	var out []ssa.CallInstruction
	for _, opens := range byFn {
		for _, b := range opens {
			for _, a := range opens {
				if a != b && runsBefore(a, b) {
					out = append(out, b)
					break
				}
			}
		}
	}
	return out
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
	seen := map[*ssa.BasicBlock]bool{}
	queue := append([]*ssa.BasicBlock(nil), a.Block().Succs...)
	for len(queue) > 0 {
		blk := queue[0]
		queue = queue[1:]
		if seen[blk] {
			continue
		}
		seen[blk] = true
		if blk == b.Block() {
			return true
		}
		queue = append(queue, blk.Succs...)
	}
	return false
}

var singleAggregatePerWithin = Rule{
	ID:        "tx/single-aggregate-per-within",
	Checks:    "each `Within` saves one aggregate: one Repository `Save` per transaction",
	Severity:  SeverityError,
	Stage:     StageExperimental,
	Mechanism: MechTx,
	Cost:      CostSSA,
	When:      []project.Capability{project.CapTransaction},
	Scope:     ScopePackage,
	Analyzer: regionRule("tx/single-aggregate-per-within", "A transaction saves one aggregate.", func(pass *analysis.Pass, _ *project.Model, r *txRegions) {
		rep := newReporter(pass)
		for _, region := range r.Regions {
			saves := 0
			for _, c := range region.Calls {
				if !isRepositorySave(c.Callee) {
					continue
				}
				if saves++; saves > 1 {
					rep.report(c.Site.Pos(), "a second Repository Save runs in the same transaction", Guidance{
						Design:    "The transaction spans two aggregates, so the consistency boundary between them is missing",
						Principle: txPrinciple + ", and other aggregates follow through Domain Events",
						Change:    "Save this aggregate from a must-run Event Handler reacting to the first aggregate's event, or redraw the aggregate when both must change atomically",
					})
				}
			}
		}
	}),
}

var noBackgroundCtxInWithin = Rule{
	ID:        "tx/no-background-ctx-in-within",
	Checks:    "inside a transaction callback, repositories and dispatchers get the callback's ctx",
	Severity:  SeverityError,
	Stage:     StageExperimental,
	Mechanism: MechTx,
	Cost:      CostSSA,
	When:      []project.Capability{project.CapTransaction},
	Scope:     ScopePackage,
	Analyzer: regionRule("tx/no-background-ctx-in-within", "Transaction callbacks pass their own ctx on.", func(pass *analysis.Pass, _ *project.Model, r *txRegions) {
		rep := newReporter(pass)
		for _, region := range r.Regions {
			for _, c := range region.Calls {
				if !takesTxCtx(c.Callee) || (c.Ctx != ctxBackground && c.Ctx != ctxOther) {
					continue
				}
				found := callName(c.Callee) + " inside a transaction callback gets a ctx from outside the callback"
				if c.Ctx == ctxBackground {
					found = callName(c.Callee) + " inside a transaction callback gets context.Background() or TODO()"
				}
				rep.report(c.Site.Pos(), found, Guidance{
					Design:    "The call leaves the transaction the callback opened, so its write commits apart from the aggregate",
					Principle: txPrinciple + "; the callback's ctx carries the transaction",
					Change:    "Pass the callback's ctx parameter",
				})
			}
		}
	}),
}

func takesTxCtx(f *types.Func) bool {
	if f == nil {
		return false
	}
	return isRepositoryType(recvType(f)) || isDispatch(f) || isSymbol(f, "outbox.MarkDone", "inbox.Inbox.JoinTx")
}

var noExternalIOInWithin = Rule{
	ID:        "tx/no-external-io-in-within",
	Checks:    "`Within`/`DoWithin` callbacks hold database writes; `Publish`, `Enqueue`, generated RPC clients and `http.Client` run before the transaction or after commit",
	Severity:  SeverityError,
	Stage:     StageExperimental,
	Mechanism: MechTx,
	Cost:      CostSSA,
	When:      []project.Capability{project.CapTransaction},
	Scope:     ScopePackage,
	Analyzer: regionRule("tx/no-external-io-in-within", "Transaction callbacks hold database writes only.", func(pass *analysis.Pass, m *project.Model, r *txRegions) {
		rep := newReporter(pass)
		for _, region := range r.Regions {
			for _, c := range region.Calls {
				if what := externalIO(m, c.Callee); what != "" {
					rep.report(c.Site.Pos(), what+" runs inside a transaction callback", Guidance{
						Design:    "The transaction waits on a system outside its rollback, so a side effect sits inside the unit of work",
						Principle: "a transaction callback holds the writes that commit together, Save then DispatchAll",
						Change:    "Call it before the transaction, or let a must-run Event Handler call it after commit",
					})
				}
			}
		}
	}),
}

var httpCalls = map[string]bool{"Do": true, "Get": true, "Post": true, "PostForm": true, "Head": true}

func externalIO(m *project.Model, f *types.Func) string {
	if f == nil || f.Pkg() == nil {
		return ""
	}
	if isSymbol(f, "message.Publisher.Publish", "task.Enqueuer.Enqueue") {
		return callName(f)
	}
	if f.Pkg().Path() == "net/http" && httpCalls[f.Name()] {
		return "net/http " + objectSymbol(f).Name
	}
	n := namedTypeOf(recvType(f))
	if n == nil || n.Obj().Pkg() == nil || !strings.HasSuffix(n.Obj().Name(), "Client") {
		return ""
	}
	if _, ok := m.Contract(n.Obj().Pkg().Path()); ok {
		return "the RPC client call " + callName(f)
	}
	return ""
}
