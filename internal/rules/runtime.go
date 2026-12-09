package rules

import (
	"go/ast"

	"golang.org/x/tools/go/analysis"

	"github.com/go-jimu/jimu/internal/project"
)

var noInit = Rule{
	ID:        "lifecycle/no-init",
	Kind:      KindStyle,
	Checks:    "hand-written packages set up state in constructors that fx provides and register through their `Module`, leaving `init()` to generated code",
	Severity:  SeverityError,
	Mechanism: MechCustom,
	Cost:      CostSyntax,
	Scope:     ScopePackage,
	Analyzer:  customRule("lifecycle/no-init", "Hand-written packages set up state in constructors.", checkNoInit),
}

func checkNoInit(pass *analysis.Pass, m *project.Model, _ project.Role) {
	for _, f := range moduleFiles(pass, m) {
		if f.Test || ast.IsGenerated(f.File) {
			continue
		}
		for _, decl := range f.File.Decls {
			if fd, ok := decl.(*ast.FuncDecl); ok && fd.Recv == nil && fd.Name.Name == "init" {
				reportAt(pass, fd.Name.Pos(), f.Rel+" declares func init", Guidance{
					Design: "A go-jimu service builds its state in constructors that fx provides, so setup runs in the order the entry composes, its errors stop startup, and tests replace it",
					Change: "Build the state in a constructor and provide it, or register it, from the package's Module",
				})
			}
		}
	}
}
