package rules

import (
	"fmt"
	"go/token"
	"go/types"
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
	Checks:    "a context reaches each collaborator, the other context or system known by the contract or client module its Port adapters depend on, through one Port per layer (domain, application) named after the collaborator; adapters reaching only `net/http` stay out of scope",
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
	var out []portAdapter
	for _, ts := range typeSpecs(productionFiles(pass)) {
		obj, ok := pass.TypesInfo.Defs[ts.Name].(*types.TypeName)
		if !ok || isPort(obj) {
			continue
		}
		a := portAdapter{Collaborators: collaboratorsOf(m, obj.Type())}
		for _, port := range candidates {
			iface := port.Type().Underlying().(*types.Interface)
			if types.Implements(obj.Type(), iface) || types.Implements(types.NewPointer(obj.Type()), iface) {
				a.Ports = append(a.Ports, port.Pkg().Path()+"."+port.Name())
			}
		}
		if len(a.Ports) > 0 && len(a.Collaborators) > 0 {
			out = append(out, a)
		}
	}
	return out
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
