package rules

import (
	"golang.org/x/tools/go/analysis"
	"golang.org/x/tools/go/analysis/passes/buildssa"

	"github.com/go-jimu/jimu/internal/project"
)

// customCheck inspects one package of the service.
type customCheck func(pass *analysis.Pass, m *project.Model, role project.Role)

func customRule(id, doc string, check customCheck) func(*project.Model) *analysis.Analyzer {
	return customAnalyzer(id, doc, nil, check)
}

func ssaRule(id, doc string, check customCheck) func(*project.Model) *analysis.Analyzer {
	return customAnalyzer(id, doc, []*analysis.Analyzer{buildssa.Analyzer}, check)
}

func customAnalyzer(id, doc string, requires []*analysis.Analyzer, check customCheck) func(*project.Model) *analysis.Analyzer {
	return func(m *project.Model) *analysis.Analyzer {
		return &analysis.Analyzer{
			Name:     analyzerName(id),
			Doc:      doc,
			Requires: requires,
			Run: func(pass *analysis.Pass) (any, error) {
				role := m.Role(pass.Pkg.Path())
				if role.Area == project.AreaExternal || role.Area == project.AreaGen {
					return nil, nil
				}
				check(pass, m, role)
				return nil, nil
			},
		}
	}
}

func ssaOf(pass *analysis.Pass) *buildssa.SSA {
	s, _ := pass.ResultOf[buildssa.Analyzer].(*buildssa.SSA)
	return s
}

func isHandlerPackage(r project.Role) bool {
	switch r.Layer {
	case project.LayerApplication:
		return r.Sub == "eventhandler"
	case project.LayerTransport:
		return r.Sub == "connectrpc" || r.Sub == "messagehandler" || r.Sub == "taskhandler"
	}
	return false
}
