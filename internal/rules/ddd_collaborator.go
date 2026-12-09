package rules

import (
	"fmt"
	"go/ast"
	"go/token"
	"go/types"
	"maps"
	"reflect"
	"slices"
	"sort"
	"strings"

	"golang.org/x/tools/go/analysis"

	"github.com/go-jimu/jimu/internal/project"
)

var onePortPerCollaborator = Rule{
	ID:        "ddd/one-port-per-collaborator",
	Kind:      KindDesign,
	Checks:    "a context reaches each collaborator, the other context, whose contracts count as one, or the system known by the client module, that its Port adapters read in the methods implementing the Port, through one Port per layer (domain, application) named after the collaborator; a Port that embeds another extends it; adapters reaching only `net/http` stay out of scope",
	Severity:  SeverityWarning,
	Mechanism: MechCustom,
	Cost:      CostTypes,
	Scope:     ScopeGlobal,
	Global: &Global{
		Facts: portFactsAnalyzer,
		Run:   runOnePortPerCollaborator,
	},
}

type portFacts struct {
	Ports    []portDecl
	Adapters []portAdapter
}

type portDecl struct {
	Name     string
	Short    string
	Context  string
	Layer    project.Layer
	Position token.Position
}

type portAdapter struct {
	Ports         []string
	Collaborators []string
}

func portFactsAnalyzer(m *project.Model) *analysis.Analyzer {
	return &analysis.Analyzer{
		Name:       "jimu_port_facts",
		Doc:        "Records the Ports a context declares and the Ports and collaborators of its infrastructure adapters.",
		ResultType: reflect.TypeFor[*portFacts](),
		Run: func(pass *analysis.Pass) (any, error) {
			f := &portFacts{}
			role := m.Role(pass.Pkg.Path())
			if pass.TypesInfo == nil || role.Area != project.AreaBusiness || role.Context == "" || strings.HasSuffix(pass.Pkg.Path(), "_test") {
				return f, nil
			}
			switch role.Layer {
			case project.LayerDomain, project.LayerApplication:
				f.Ports = declaredPorts(pass, role)
			case project.LayerInfrastructure:
				f.Adapters = portAdapters(pass, m, role)
			}
			return f, nil
		},
	}
}

func declaredPorts(pass *analysis.Pass, role project.Role) []portDecl {
	var out []portDecl
	for _, ts := range typeSpecs(productionFiles(pass)) {
		obj, ok := pass.TypesInfo.Defs[ts.Name].(*types.TypeName)
		if ok && isPort(obj) {
			out = append(out, portDecl{
				Name:     obj.Pkg().Path() + "." + obj.Name(),
				Short:    obj.Pkg().Name() + "." + obj.Name(),
				Context:  role.Context,
				Layer:    role.Layer,
				Position: pass.Fset.Position(ts.Name.Pos()),
			})
		}
	}
	return out
}

func isPort(obj *types.TypeName) bool {
	iface, ok := obj.Type().Underlying().(*types.Interface)
	return ok && obj.Exported() && !obj.IsAlias() && iface.NumMethods() > 0
}

func portAdapters(pass *analysis.Pass, m *project.Model, role project.Role) []portAdapter {
	var candidates []*types.TypeName
	for _, imp := range pass.Pkg.Imports() {
		r := m.Role(imp.Path())
		if r.Context != role.Context || (r.Layer != project.LayerDomain && r.Layer != project.LayerApplication) {
			continue
		}
		for _, name := range imp.Scope().Names() {
			if tn, ok := imp.Scope().Lookup(name).(*types.TypeName); ok && isPort(tn) {
				candidates = append(candidates, tn)
			}
		}
	}
	methods := methodDecls(pass)
	var out []portAdapter
	for _, ts := range typeSpecs(productionFiles(pass)) {
		obj, ok := pass.TypesInfo.Defs[ts.Name].(*types.TypeName)
		if !ok || isPort(obj) {
			continue
		}
		whole := collaboratorsOf(m, obj.Type())
		if len(whole) == 0 {
			continue
		}
		var implemented []*types.TypeName
		for _, port := range candidates {
			iface := port.Type().Underlying().(*types.Interface)
			if types.Implements(obj.Type(), iface) || types.Implements(types.NewPointer(obj.Type()), iface) {
				implemented = append(implemented, port)
			}
		}
		for _, port := range implemented {
			if slices.ContainsFunc(implemented, func(other *types.TypeName) bool { return embeds(other, port) }) {
				continue
			}
			reached := reachedBy(pass, m, obj, port, methods)
			if len(reached) == 0 {
				reached = whole
			}
			out = append(out, portAdapter{Ports: []string{port.Pkg().Path() + "." + port.Name()}, Collaborators: reached})
		}
	}
	return out
}

// embeds reports whether the interface outer names embeds the interface inner names.
func embeds(outer, inner *types.TypeName) bool {
	iface, ok := outer.Type().Underlying().(*types.Interface)
	if !ok || outer == inner {
		return false
	}
	for t := range iface.EmbeddedTypes() {
		if n := namedTypeOf(t); n != nil && n.Obj() == inner {
			return true
		}
	}
	return false
}

// methodDecls returns the method declarations of the package by receiver type and method name.
func methodDecls(pass *analysis.Pass) map[*types.TypeName]map[string]*ast.FuncDecl {
	out := map[*types.TypeName]map[string]*ast.FuncDecl{}
	for _, f := range productionFiles(pass) {
		for _, decl := range f.Decls {
			fd, ok := decl.(*ast.FuncDecl)
			if !ok || fd.Recv == nil || fd.Body == nil {
				continue
			}
			fn, ok := pass.TypesInfo.Defs[fd.Name].(*types.Func)
			if !ok {
				continue
			}
			n := namedTypeOf(recvType(fn))
			if n == nil {
				continue
			}
			if out[n.Obj()] == nil {
				out[n.Obj()] = map[string]*ast.FuncDecl{}
			}
			out[n.Obj()][fd.Name.Name] = fd
		}
	}
	return out
}

// reachedBy returns the collaborators behind the fields of adapter that its methods implementing port read.
func reachedBy(pass *analysis.Pass, m *project.Model, adapter, port *types.TypeName, methods map[*types.TypeName]map[string]*ast.FuncDecl) []string {
	iface := port.Type().Underlying().(*types.Interface)
	found := map[string]bool{}
	for method := range iface.Methods() {
		fd := methods[adapter][method.Name()]
		if fd == nil {
			continue
		}
		ast.Inspect(fd.Body, func(n ast.Node) bool {
			sel, ok := n.(*ast.SelectorExpr)
			if !ok {
				return true
			}
			if s := pass.TypesInfo.Selections[sel]; s != nil && s.Kind() == types.FieldVal {
				if n := namedTypeOf(s.Recv()); n != nil && n.Obj() == adapter {
					collectCollaborators(m, s.Obj().Type(), false, found)
				}
			}
			return true
		})
	}
	return slices.Sorted(maps.Keys(found))
}

func collaboratorsOf(m *project.Model, t types.Type) []string {
	st, ok := t.Underlying().(*types.Struct)
	if !ok {
		return nil
	}
	found := map[string]bool{}
	for i := range st.NumFields() {
		collectCollaborators(m, st.Field(i).Type(), false, found)
	}
	out := make([]string, 0, len(found))
	for a := range found {
		out = append(out, a)
	}
	sort.Strings(out)
	return out
}

func collectCollaborators(m *project.Model, t types.Type, pointer bool, found map[string]bool) {
	switch t := types.Unalias(t).(type) {
	case *types.Pointer:
		collectCollaborators(m, t.Elem(), true, found)
	case *types.Slice:
		collectCollaborators(m, t.Elem(), false, found)
	case *types.Array:
		collectCollaborators(m, t.Elem(), false, found)
	case *types.Map:
		collectCollaborators(m, t.Key(), false, found)
		collectCollaborators(m, t.Elem(), false, found)
	case *types.Named:
		if a := collaboratorOf(m, t, pointer); a != "" {
			found[a] = true
		}
	}
}

func collaboratorOf(m *project.Model, n *types.Named, pointer bool) string {
	pkg := n.Obj().Pkg()
	if pkg == nil {
		return ""
	}
	if c, ok := m.Contract(pkg.Path()); ok {
		if c.Conventional() {
			return "the " + c.Context + " context"
		}
		return "contract " + c.ProtoPackage
	}
	_, isInterface := n.Underlying().(*types.Interface)
	_, isStruct := n.Underlying().(*types.Struct)
	module := m.ModuleOf(pkg.Path())
	switch {
	case !isInterface && (!pointer || !isStruct), module == "", strings.HasPrefix(module, "github.com/go-jimu/"), len(project.Categorize(pkg.Path())) > 0:
		return ""
	}
	return "client module " + module
}

type collaboratorGroup struct {
	context      string
	layer        project.Layer
	collaborator string
}

func runOnePortPerCollaborator(_ *project.Model, facts []any) []Finding {
	ports := map[string]portDecl{}
	var adapters []portAdapter
	for _, f := range facts {
		if pf, ok := f.(*portFacts); ok && pf != nil {
			for _, p := range pf.Ports {
				ports[p.Name] = p
			}
			adapters = append(adapters, pf.Adapters...)
		}
	}
	groups := map[collaboratorGroup][]portDecl{}
	for _, a := range adapters {
		for _, collaborator := range a.Collaborators {
			for _, name := range a.Ports {
				p, ok := ports[name]
				g := collaboratorGroup{p.Context, p.Layer, collaborator}
				if ok && !slices.ContainsFunc(groups[g], func(q portDecl) bool { return q.Name == name }) {
					groups[g] = append(groups[g], p)
				}
			}
		}
	}
	var findings []Finding
	for g, members := range groups {
		if len(members) < 2 {
			continue
		}
		sort.Slice(members, func(i, j int) bool { return members[i].Short < members[j].Short })
		for _, p := range members {
			findings = append(findings, Finding{Position: p.Position, Message: splitCollaboratorMessage(g, p, members)})
		}
	}
	sort.Slice(findings, func(i, j int) bool { return findings[i].Message < findings[j].Message })
	return findings
}

func splitCollaboratorMessage(g collaboratorGroup, p portDecl, members []portDecl) string {
	var others, all []string
	for _, q := range members {
		all = append(all, q.Short)
		if q.Name != p.Name {
			others = append(others, q.Short)
		}
	}
	kind, example := "Domain-owned Port", "Billing"
	if g.layer == project.LayerApplication {
		kind, example = "Application Port", "BillingPort"
	}
	return Message(fmt.Sprintf("Port %s shares %s with %s", p.Short, g.collaborator, joinAnd(others)), Guidance{
		Design:    "The Ports follow use cases instead of the collaborator, so one collaborator is split across several Ports",
		Principle: "a Port is named after the collaborator it reaches and exposes that collaborator's capabilities as its methods",
		Change:    fmt.Sprintf("Merge %s into one %s named after the collaborator (such as %s), with a method per capability, implemented by one adapter", joinAnd(all), kind, example),
	})
}

func joinAnd(items []string) string {
	if len(items) < 2 {
		return strings.Join(items, "")
	}
	return strings.Join(items[:len(items)-1], ", ") + " and " + items[len(items)-1]
}
