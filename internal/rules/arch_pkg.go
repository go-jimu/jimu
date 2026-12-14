package rules

import (
	"go/ast"
	"go/types"
	"maps"
	"reflect"
	"slices"
	"sort"
	"strings"

	"golang.org/x/tools/go/analysis"

	"github.com/go-jimu/jimu/internal/project"
)

// lookedThrough are the import policies a layer is held to for what it reaches through a shared component.
var lookedThrough = []string{"arch/domain-denylist", "arch/layer-direction", "arch/core-no-contrib-or-sdk", "arch/provider-placement", "arch/contract-visibility", "obs/no-manual-span-in-business"}

var pkgShared = Rule{
	ID:        "arch/pkg-shared",
	Kind:      KindDesign,
	Checks:    "`internal/pkg` holds the components the service reuses; outside `runtime` and `clients` a package of it imports its sibling packages and libraries, leaving the contexts, `internal/pkg/runtime`, `internal/pkg/clients`, `cmd`, contracts and fx to the packages that own them, and a `clients` package leaves fx to the runtime too. An interface it declares has its implementations beside it: a function of a runtime module, a client or a context's infrastructure or transport that returns one is reported, since a capability that needs a provider is a Port. A full run also looks through it: a context's layer that imports a shared component is held to the libraries that component imports, directly or through its siblings, by the layer's own import rules, and its exported types are held to names that every context's `domain` leaves free; a test support package (`*test`) is exempt",
	Severity:  SeverityError,
	Mechanism: MechCustom,
	Cost:      CostTypes,
	Scope:     ScopeGlobal,
	Global:    &Global{Run: runPkgShared},
	Analyzer:  withPkgFacts(importPolicy("arch/pkg-shared", "internal/pkg holds the components the service reuses.", exceptTestSupport(pkgRows), nil)),
}

var pkgRows = []importRow{
	{
		from: inArea(project.AreaPkg),
		to: func(_ Source, t Target) bool {
			return t.Contract != nil || t.Role.Area != project.AreaExternal && t.Role.Area != project.AreaPkg
		},
		Guidance: Guidance{
			Design:    "A shared component depends on a context, the runtime, a client or a contract, so every package that reuses it depends on that too",
			Principle: "internal/pkg holds what the service's packages reuse, and its packages stand on libraries and on each other",
			Change:    "Move the package into internal/pkg/runtime when the process starts or composes it, into internal/pkg/clients when it speaks to another system for several contexts, or into the context that owns the concept",
		},
	},
	{
		from: inArea(project.AreaPkg, project.AreaClients),
		to:   toCategory(project.CatDI),
		Guidance: Guidance{
			Design:    "A library wires itself, so the composition of the process is spread over the packages it composes",
			Principle: "a shared component and a client export constructors, and internal/pkg/runtime provides the values the process has one of",
			Change:    "Keep the package where it is with its constructor, and move the fx declaration into a module of internal/pkg/runtime, which provides the value with fx.Provide",
		},
	},
}

// pkgFacts are the facts of arch/pkg-shared: the type names a domain package or a shared component declares and the imports of the package.
type pkgFacts struct {
	Names *typeNameFacts
	Graph *graphFacts
}

// withPkgFacts returns the analyzer of rule with the check of interfaces shared components declare, and the package's type names and imports as its result.
func withPkgFacts(rule func(*project.Model) *analysis.Analyzer) func(*project.Model) *analysis.Analyzer {
	return func(m *project.Model) *analysis.Analyzer {
		a := rule(m)
		check := a.Run
		a.ResultType = reflect.TypeFor[*pkgFacts]()
		a.Run = func(pass *analysis.Pass) (any, error) {
			if _, err := check(pass); err != nil {
				return nil, err
			}
			checkPkgInterfaces(pass, m)
			return &pkgFacts{Names: typeNames(pass, m), Graph: graphOf(pass)}, nil
		}
		return a
	}
}

// adaptsProviders reports whether role is a place that adapts providers: a runtime module, a client, or a context's infrastructure or transport.
func adaptsProviders(role project.Role) bool {
	switch role.Area {
	case project.AreaRuntime, project.AreaClients:
		return true
	case project.AreaBusiness:
		return role.Layer == project.LayerInfrastructure || role.Layer == project.LayerTransport
	}
	return false
}

func checkPkgInterfaces(pass *analysis.Pass, m *project.Model) {
	role := m.Role(pass.Pkg.Path())
	if pass.TypesInfo == nil || !adaptsProviders(role) || isTestSupport(pass.Pkg) || strings.HasSuffix(pass.Pkg.Path(), "_test") {
		return
	}
	rel := relPath(m, pass.Pkg.Path())
	for _, fn := range funcDecls(productionFiles(pass)) {
		if fn.Type.Results == nil {
			continue
		}
		for _, field := range fn.Type.Results.List {
			iface, ok := pkgInterface(m, pass.TypesInfo.TypeOf(field.Type))
			if !ok {
				continue
			}
			pass.Reportf(field.Type.Pos(), "%s", Message(
				rel+" returns "+iface+" from "+funcName(fn)+", an interface of internal/pkg",
				Guidance{
					Design:    "A shared component's interface is implemented where providers are adapted, so a call on it reaches another system from every place that uses the interface, a transaction included",
					Principle: "an interface of internal/pkg has its implementations beside it, and a capability that needs another system is a Port its context declares",
					Change:    "Declare the capability as a Domain-owned or Application Port in each context that needs it and implement it here behind that Port; keep in internal/pkg the implementations that stand on libraries alone",
				},
			))
		}
	}
}

// pkgInterface returns the name of the interface t when a shared component outside runtime and clients declares it.
func pkgInterface(m *project.Model, t types.Type) (string, bool) {
	named, ok := types.Unalias(t).(*types.Named)
	if !ok || named.Obj().Pkg() == nil || !types.IsInterface(named) {
		return "", false
	}
	path := named.Obj().Pkg().Path()
	if m.Role(path).Area != project.AreaPkg || project.IsTestSupport(path) {
		return "", false
	}
	return named.Obj().Pkg().Name() + "." + named.Obj().Name(), true
}

func funcName(fn *ast.FuncDecl) string {
	if fn.Recv == nil || len(fn.Recv.List) == 0 {
		return fn.Name.Name
	}
	return ReceiverName(fn.Recv.List[0].Type) + "." + fn.Name.Name
}

func runPkgShared(m *project.Model, facts []any) []Finding {
	var names []*typeNameFacts
	var graphs []*graphFacts
	for _, fact := range facts {
		if f, ok := fact.(*pkgFacts); ok && f != nil {
			names = append(names, f.Names)
			graphs = append(graphs, f.Graph)
		}
	}
	findings := append(pkgNamesOutsideDomain(names), lookThroughPkg(m, graphFrom(graphs))...)
	sort.SliceStable(findings, func(i, j int) bool { return findings[i].Position.String() < findings[j].Position.String() })
	return findings
}

// lookThroughPkg holds each context package to the libraries the shared components it imports reach, by the rows of the layer's import policies.
func lookThroughPkg(m *project.Model, g graph) []Finding {
	var findings []Finding
	for _, path := range slices.Sorted(maps.Keys(g)) {
		role := m.Role(path)
		if role.Area != project.AreaBusiness || role.Context == "" || project.IsTestSupport(path) {
			continue
		}
		for _, imp := range g[path].Imports {
			if m.Role(imp.Path).Area != project.AreaPkg || project.IsTestSupport(imp.Path) {
				continue
			}
			src := Source{Path: path, Rel: relPath(m, path), Role: role, File: imp.File}
			if msg, ok := throughPkg(m, g, src, imp.Path); ok {
				findings = append(findings, Finding{Position: imp.Position, Message: msg})
			}
		}
	}
	return findings
}

// throughPkg returns the message of the first import policy row that src breaks through the shared component at path.
func throughPkg(m *project.Model, g graph, src Source, path string) (string, bool) {
	type step struct {
		path string
		via  []string
	}
	seen := map[string]bool{}
	queue := []step{{path, []string{relPath(m, path)}}}
	for len(queue) > 0 {
		cur := queue[0]
		queue = queue[1:]
		if seen[cur.path] || g[cur.path] == nil {
			continue
		}
		seen[cur.path] = true
		for _, imp := range g[cur.path].Imports {
			t := imp.target(m)
			switch {
			case t.Role.Area == project.AreaPkg:
				queue = append(queue, step{imp.Path, append(slices.Clone(cur.via), relPath(m, imp.Path))})
				continue
			case t.Role.Area != project.AreaExternal:
				continue
			}
			t.Via = cur.via
			for _, id := range lookedThrough {
				for _, r := range policies[id] {
					if r.from(src) && r.to(src, t) {
						return r.message(src, t), true
					}
				}
			}
		}
	}
	return "", false
}
