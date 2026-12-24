package rules

import (
	"go/token"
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
	return func(m *project.Model) *analysis.Analyzer {
		return customAnalyzer(id, doc, []*analysis.Analyzer{buildssa.Analyzer, funcSummaryAnalyzer(m)}, check)(m)
	}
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

// isHandlerType reports whether t is a handler: it implements a registration interface, or lives in a handler layer and has a method a typed Bind takes.
func isHandlerType(m *project.Model, t types.Type, from *types.Package) bool {
	if t == nil || isGeneratedClient(t) {
		return false
	}
	for _, iface := range registrationInterfaces(t, from) {
		if types.Implements(t, iface) || types.Implements(types.NewPointer(t), iface) {
			return true
		}
	}
	return inHandlerLayer(m, t) && hasBoundMethod(t)
}

// inHandlerLayer reports whether t is a concrete type declared in application or transport, which hold the handlers; elsewhere a method of a handler's shape is a Port's.
func inHandlerLayer(m *project.Model, t types.Type) bool {
	n := namedTypeOf(t)
	if n == nil || n.Obj().Pkg() == nil || types.IsInterface(n) {
		return false
	}
	layer := m.Role(n.Obj().Pkg().Path()).Layer
	return layer == project.LayerApplication || layer == project.LayerTransport
}

// hasBoundMethod reports whether t has an exported method of a shape that event.Bind, outbox.Bind, message.Bind or task.Bind takes.
func hasBoundMethod(t types.Type) bool {
	if _, ptr := types.Unalias(t).(*types.Pointer); !ptr && !types.IsInterface(t) {
		t = types.NewPointer(t)
	}
	for sel := range types.NewMethodSet(t).Methods() {
		if f, ok := sel.Obj().(*types.Func); ok && f.Exported() && isBoundShape(f.Signature()) {
			return true
		}
	}
	return false
}

// isHandlerMethod reports whether the method name of t with signature sig is a handler: a registration interface t implements declares it, or t lives in a handler layer and it is exported with a shape a typed Bind takes.
func isHandlerMethod(m *project.Model, t types.Type, name string, sig *types.Signature, from *types.Package) bool {
	if t == nil || isGeneratedClient(t) {
		return false
	}
	if token.IsExported(name) && isBoundShape(sig) && inHandlerLayer(m, t) {
		return true
	}
	for _, iface := range registrationInterfaces(t, from) {
		if !types.Implements(t, iface) && !types.Implements(types.NewPointer(t), iface) {
			continue
		}
		for method := range iface.Methods() {
			if method.Name() == name {
				return true
			}
		}
	}
	return false
}

// isBoundShape reports whether sig takes a context and then one event.Event, or a message.Message or task.Task with its payload, and returns at most an error.
func isBoundShape(sig *types.Signature) bool {
	params, results := sig.Params(), sig.Results()
	if params.Len() < 2 || !isContext(params.At(0).Type()) || results.Len() > 1 || results.Len() == 1 && !isErrorType(results.At(0).Type()) {
		return false
	}
	second := params.At(1).Type()
	switch params.Len() {
	case 2:
		return isEventType(second)
	case 3:
		return results.Len() == 1 && (isNamedSymbol(second, "message.Message") || isNamedSymbol(second, "task.Task"))
	}
	return false
}

// isEventType reports whether t is event.Event or a named type implementing it.
func isEventType(t types.Type) bool {
	n := namedTypeOf(t)
	if n == nil || n.Obj().Pkg() == nil {
		return false
	}
	if isSymbol(n.Obj(), "event.Event") {
		return true
	}
	iface := importedInterface(n.Obj().Pkg(), "event.Event")
	return iface != nil && (types.Implements(t, iface) || types.Implements(types.NewPointer(t), iface))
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
