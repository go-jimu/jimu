package rules

import (
	"go/types"
	"strings"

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

var handlerInterfaces = []string{"event.Handler", "outbox.Handler", "message.Handler", "task.Handler"}

func isHandlerType(t types.Type, from *types.Package) bool {
	if t == nil || isGeneratedClient(t) {
		return false
	}
	for _, iface := range registrationInterfaces(t, from) {
		if types.Implements(t, iface) || types.Implements(types.NewPointer(t), iface) {
			return true
		}
	}
	return false
}

// isGeneratedClient reports whether t is the client interface connect generates beside a handler, which has the handler's methods and calls the service.
func isGeneratedClient(t types.Type) bool {
	n := namedTypeOf(t)
	return n != nil && n.Obj().Pkg() != nil && types.IsInterface(n) && strings.HasSuffix(n.Obj().Pkg().Name(), "connect") && strings.HasSuffix(n.Obj().Name(), "Client")
}

func registrationInterfaces(t types.Type, from *types.Package) []*types.Interface {
	var out []*types.Interface
	n := namedTypeOf(t)
	if n == nil || n.Obj().Pkg() == nil {
		return nil
	}
	pkgs := append([]*types.Package{n.Obj().Pkg(), from}, n.Obj().Pkg().Imports()...)
	pkgs = append(pkgs, from.Imports()...)
	for _, pkg := range pkgs {
		connect := strings.HasSuffix(pkg.Name(), "connect")
		for _, name := range pkg.Scope().Names() {
			tn, ok := pkg.Scope().Lookup(name).(*types.TypeName)
			if !ok {
				continue
			}
			iface, ok := tn.Type().Underlying().(*types.Interface)
			if ok && iface.NumMethods() > 0 && (connect && strings.HasSuffix(name, "Handler") || isSymbol(tn, handlerInterfaces...)) {
				out = append(out, iface)
			}
		}
	}
	return out
}
