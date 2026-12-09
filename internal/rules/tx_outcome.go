package rules

import (
	"go/ast"
	"go/token"
	"go/types"

	"golang.org/x/tools/go/analysis"

	"github.com/go-jimu/jimu/internal/project"
)

var outcomeUnknownBeforeCancel = Rule{
	ID:        "tx/outcome-unknown-before-cancel",
	Kind:      KindDesign,
	Checks:    "transport error mapping matches `transaction.ErrOutcomeUnknown` before `context.Canceled`/`DeadlineExceeded`",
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
		outcome := token.NoPos
		ast.Inspect(fd.Body, func(n ast.Node) bool {
			for _, target := range matchedErrors(pass.TypesInfo, n) {
				switch {
				case isSymbol(target, "transaction.ErrOutcomeUnknown", "idempotency.ErrOutcomeUnknown"):
					if !outcome.IsValid() {
						outcome = n.Pos()
					}
				case target.Pkg() != nil && target.Pkg().Path() == "context" && (target.Name() == "Canceled" || target.Name() == "DeadlineExceeded"):
					if !outcome.IsValid() {
						reportAt(pass, n.Pos(), fd.Name.Name+" matches context."+target.Name()+" before transaction.ErrOutcomeUnknown", Guidance{
							Design:    "A commit canceled at its end may have committed, and this mapping reports it to the caller as a plain cancellation",
							Principle: "a transaction's outcome crosses the boundary as it is, known or unknown",
							Change:    "Match transaction.ErrOutcomeUnknown ahead of the context." + target.Name() + " case, so the caller learns to check before retrying",
						})
					}
				}
			}
			return true
		})
	}
}

func matchedErrors(info *types.Info, n ast.Node) []types.Object {
	var exprs []ast.Expr
	switch n := n.(type) {
	case *ast.CallExpr:
		if fn, ok := calleeOf(info, n).(*types.Func); ok && fn.Pkg() != nil && fn.Pkg().Path() == "errors" && fn.Name() == "Is" && len(n.Args) == 2 {
			exprs = append(exprs, n.Args[1])
		}
	case *ast.BinaryExpr:
		if n.Op == token.EQL {
			exprs = append(exprs, n.X, n.Y)
		}
	}
	var out []types.Object
	for _, e := range exprs {
		var id *ast.Ident
		switch e := ast.Unparen(e).(type) {
		case *ast.Ident:
			id = e
		case *ast.SelectorExpr:
			id = e.Sel
		}
		if id != nil {
			if v, ok := info.Uses[id].(*types.Var); ok {
				out = append(out, v)
			}
		}
	}
	return out
}
