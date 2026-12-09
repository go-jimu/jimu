package rules

import (
	"cmp"
	"go/ast"
	"go/token"
	"go/types"

	"golang.org/x/tools/go/analysis"

	"github.com/go-jimu/jimu/internal/project"
)

var outcomeUnknownBeforeCancel = Rule{
	ID:        "tx/outcome-unknown-before-cancel",
	Kind:      KindDesign,
	Checks:    "a transport function that matches both `transaction.ErrOutcomeUnknown` and `context.Canceled`/`DeadlineExceeded`, through `errors.Is`, `==` or a switch case, matches `ErrOutcomeUnknown` first",
	Severity:  SeverityError,
	Mechanism: MechCustom,
	Cost:      CostTypes,
	When:      []project.Capability{project.CapTransaction},
	Scope:     ScopePackage,
	Analyzer:  customRule("tx/outcome-unknown-before-cancel", "An unknown commit outcome is matched before a context end.", checkOutcomeOrder),
}

func checkOutcomeOrder(pass *analysis.Pass, _ *project.Model, role project.Role) {
	if role.Layer != project.LayerTransport || pass.TypesInfo == nil {
		return
	}
	for _, fd := range funcDecls(productionFiles(pass)) {
		matches := errorMatches(pass.TypesInfo, fd.Body)
		outcome := token.NoPos
		for _, mt := range matches {
			if isSymbol(mt.target, "transaction.ErrOutcomeUnknown", "idempotency.ErrOutcomeUnknown") && (!outcome.IsValid() || mt.pos < outcome) {
				outcome = mt.pos
			}
		}
		if !outcome.IsValid() {
			continue
		}
		for _, mt := range matches {
			if mt.pos > outcome || mt.target.Pkg() == nil || mt.target.Pkg().Path() != "context" || (mt.target.Name() != "Canceled" && mt.target.Name() != "DeadlineExceeded") {
				continue
			}
			reportAt(pass, mt.pos, fd.Name.Name+" matches context."+mt.target.Name()+" before transaction.ErrOutcomeUnknown", Guidance{
				Design:    "A commit canceled at its end may have committed, and this mapping reports it to the caller as a plain cancellation",
				Principle: "a transaction's outcome crosses the boundary as it is, known or unknown",
				Change:    "Match transaction.ErrOutcomeUnknown ahead of the context." + mt.target.Name() + " case, so the caller learns to check before retrying",
			})
		}
	}
}

// errorMatch is one comparison of an error against a sentinel, at the comparison or, in a switch, at the case expression.
type errorMatch struct {
	pos    token.Pos
	target types.Object
}

// errorMatches returns the sentinel matches in body, through errors.Is, == or !=, and switch cases, leaving out func literals other than those called where they are written.
func errorMatches(info *types.Info, body *ast.BlockStmt) []errorMatch {
	inPlace := map[*ast.FuncLit]bool{}
	ast.Inspect(body, func(n ast.Node) bool {
		if call, ok := n.(*ast.CallExpr); ok {
			if lit, ok := ast.Unparen(call.Fun).(*ast.FuncLit); ok {
				inPlace[lit] = true
			}
		}
		return true
	})
	var out []errorMatch
	ast.Inspect(body, func(n ast.Node) bool {
		if n == nil {
			return false
		}
		var exprs []ast.Expr
		at := n.Pos()
		switch n := n.(type) {
		case *ast.FuncLit:
			return inPlace[n]
		case *ast.CallExpr:
			if fn, ok := calleeOf(info, n).(*types.Func); ok && fn.Pkg() != nil && fn.Pkg().Path() == "errors" && fn.Name() == "Is" && len(n.Args) == 2 {
				exprs = append(exprs, n.Args[1])
			}
		case *ast.BinaryExpr:
			if n.Op == token.EQL || n.Op == token.NEQ {
				exprs = append(exprs, n.X, n.Y)
			}
		case *ast.SwitchStmt:
			if n.Tag != nil {
				at = token.NoPos
				for _, stmt := range n.Body.List {
					if clause, ok := stmt.(*ast.CaseClause); ok {
						exprs = append(exprs, clause.List...)
					}
				}
			}
		}
		for _, e := range exprs {
			if v := sentinel(info, e); v != nil {
				out = append(out, errorMatch{pos: cmp.Or(at, e.Pos()), target: v})
			}
		}
		return true
	})
	return out
}

func sentinel(info *types.Info, e ast.Expr) types.Object {
	var id *ast.Ident
	switch e := ast.Unparen(e).(type) {
	case *ast.Ident:
		id = e
	case *ast.SelectorExpr:
		id = e.Sel
	}
	if id == nil {
		return nil
	}
	if v, ok := info.Uses[id].(*types.Var); ok {
		return v
	}
	return nil
}
