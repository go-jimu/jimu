package rules

import (
	"go/token"
	"maps"
	"slices"
	"strings"

	"github.com/go-jimu/jimu/internal/project"
)

const clientsPrinciple = "internal/pkg/clients holds, one package per system, the clients several contexts share, each a library in that system's language"

var clientsLibrary = Rule{
	ID:        "arch/clients-library",
	Kind:      KindDesign,
	Checks:    "`internal/pkg/clients/<system>` holds a client of another system that several contexts share: a library in that system's language, which imports libraries, shared components and other clients, and leaves the contexts, `internal/pkg/runtime`, `cmd`, the service's contracts and every package outside the service's homes to their owners; `arch/pkg-shared` reports fx there and `arch/provider-placement` a storage, cache, Kafka or task queue client; a test support package (`*test`) is exempt",
	Severity:  SeverityError,
	Mechanism: MechImport,
	Cost:      CostSyntax,
	Scope:     ScopePackage,
	Analyzer: importPolicy("arch/clients-library", "A shared client is a library in another system's language.", exceptTestSupport([]importRow{
		{
			from: inArea(project.AreaClients),
			to: func(_ Source, t Target) bool {
				switch t.Role.Area {
				case project.AreaExternal, project.AreaPkg, project.AreaClients:
					return false
				}
				return true
			},
			Guidance: Guidance{
				Design:    "A client of another system depends on the service that uses it, so the system's language and the service's are mixed in one package",
				Principle: clientsPrinciple,
				Change:    "Keep in the client the system's wire types and calls, map them to a context's types in that context's infrastructure, behind the Port it declares, and let internal/pkg/runtime provide the client's one instance",
			},
		},
	}), []packageRow{
		{
			match: func(s Source) bool { return s.Role.Area == project.AreaClients && s.Role.Sub == "" },
			found: func(s Source) string { return s.Rel + " is a package of its own" },
			Guidance: Guidance{
				Design:    "Code sits beside the clients without naming a system, so what it speaks to is unstated",
				Principle: clientsPrinciple,
				Change:    "Move the code into internal/pkg/clients/<system>, named after the system it speaks to, or into internal/pkg when several clients share it",
			},
		},
	}),
}

var clientsShared = Rule{
	ID:        "arch/clients-shared",
	Kind:      KindDesign,
	Checks:    "a client under `internal/pkg/clients` is imported by at least two contexts of a service that has several; one a single context imports is that context's adapter to the system and belongs in its `infrastructure` (heuristic: lint reads who imports the client, while who owns the relationship to the system is decided in the design, so a client whose second context is still to come is reported too)",
	Severity:  SeverityWarning,
	Mechanism: MechCustom,
	Cost:      CostTypes,
	Scope:     ScopeGlobal,
	Global:    joinGlobal(graphAnalyzer, checkClientsShared),
}

func graphFromFacts(facts []any) graph {
	var graphs []*graphFacts
	for _, fact := range facts {
		if f, ok := fact.(*graphFacts); ok {
			graphs = append(graphs, f)
		}
	}
	return graphFrom(graphs)
}

func checkClientsShared(m *project.Model, facts []any) []Finding {
	if len(m.Contexts()) < 2 {
		return nil
	}
	g := graphFromFacts(facts)
	users := map[string]map[string]bool{}
	for path, pkg := range g {
		role := m.Role(path)
		if role.Area != project.AreaBusiness || role.Context == "" || project.IsTestSupport(path) {
			continue
		}
		for _, imp := range pkg.Imports {
			if system, ok := clientSystem(m, imp.Path); ok {
				if users[system] == nil {
					users[system] = map[string]bool{}
				}
				users[system][role.Context] = true
			}
		}
	}
	var findings []Finding
	for _, system := range slices.Sorted(maps.Keys(users)) {
		if len(users[system]) != 1 {
			continue
		}
		ctx := slices.Collect(maps.Keys(users[system]))[0]
		dir := project.ClientsDir + "/" + system
		findings = append(findings, Finding{Position: clientPosition(m, g, system), Message: Message(
			dir+" is imported by the context "+ctx+" alone",
			Guidance{
				Design:    "A client one context uses sits where every context shares it, so that context's adapter to the system lives outside the context",
				Principle: "a context owns its adapters, and internal/pkg/clients holds the clients several contexts share",
				Change:    "Move the client into " + project.ContextDir(ctx) + "/infrastructure, behind the Port the context declares for the system; it returns here when a second context reaches the system through a Port of its own",
			},
		)})
	}
	return findings
}

// clientSystem returns the system directory under internal/pkg/clients that holds the package at path.
func clientSystem(m *project.Model, path string) (string, bool) {
	role := m.Role(path)
	if role.Area != project.AreaClients || role.Sub == "" || project.IsTestSupport(path) {
		return "", false
	}
	system, _, _ := strings.Cut(role.Sub, "/")
	return system, true
}

// clientPosition returns the package clause of the client of system, of its shortest package path.
func clientPosition(m *project.Model, g graph, system string) (pos token.Position) {
	best := ""
	for path, pkg := range g {
		if s, ok := clientSystem(m, path); ok && s == system && (best == "" || len(path) < len(best) || len(path) == len(best) && path < best) {
			best, pos = path, pkg.Package
		}
	}
	return pos
}
