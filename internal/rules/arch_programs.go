package rules

import (
	"maps"
	"slices"
	"sort"
	"strings"

	"github.com/go-jimu/jimu/internal/project"
)

const programPrinciple = "each package of a service belongs to a context, to internal/pkg or to another program of the module, and programs of one module share a wire contract alone"

var programBoundary = Rule{
	ID:        "arch/program-boundary",
	Kind:      KindDesign,
	Checks:    "a module holds one service and may hold other programs: an entry under `cmd` that imports a context or `internal/pkg/runtime` is an entry of the service, and any other entry is another program. A package outside the contexts, `internal/pkg`, `cmd` and the generated code that an entry of the service runs is reported, unless another program runs it too and it imports what domain may, which makes it the wire contract the two share; a package another program runs imports libraries, shared components and clients, leaving the contexts and the runtime modules to the service; a package only tests reach and a test support package (`*test`) are free",
	Severity:  SeverityError,
	Mechanism: MechCustom,
	Cost:      CostTypes,
	Scope:     ScopeGlobal,
	Global:    joinGlobal(graphAnalyzer, checkProgramBoundary),
}

// programs are the packages each kind of entry runs, with one entry that runs each.
type programs struct {
	service map[string]string
	other   map[string]string
}

func checkProgramBoundary(m *project.Model, facts []any) []Finding {
	g := graphFromFacts(facts)
	p := programsOf(m, g)
	if len(p.service) == 0 {
		return nil
	}
	var findings []Finding
	for _, path := range slices.Sorted(maps.Keys(g)) {
		if !unplaced(m.Role(path)) || project.IsTestSupport(path) {
			continue
		}
		rel := relPath(m, path)
		serviceEntry, inService := p.service[path]
		otherEntry, inOther := p.other[path]
		switch {
		case inService && !inOther:
			findings = append(findings, Finding{Position: g[path].Package, Message: Message(
				rel+" runs in the service from "+serviceEntry+" and sits outside its contexts and internal/pkg",
				Guidance{
					Design:    "The service runs a package that sits in none of its homes, so the rules have nothing to hold it to",
					Principle: programPrinciple,
					Change:    "Move a business concept into the context that owns it, what the process starts into internal/pkg/runtime, a client several contexts share into internal/pkg/clients/<system> and other shared code into internal/pkg; code of another program gets an entry of its own under cmd",
				},
			)})
		case inService:
			if imp, ok := beyondContract(m, g[path]); ok {
				findings = append(findings, Finding{Position: imp.Position, Message: Message(
					rel+", which "+serviceEntry+" and "+otherEntry+" both run, imports "+imported(imp),
					Guidance{
						Design:    "Two programs share code that does more than describe what passes between them, so one program runs the other's behaviour",
						Principle: programPrinciple,
						Change:    "Keep in the shared package the types and constants of the contract, which stand on value libraries, and move the rest into the program that runs it",
					},
				)})
			}
		case inOther:
			for _, imp := range g[path].Imports {
				if ownedByService(m.Role(imp.Path)) {
					findings = append(findings, Finding{Position: imp.Position, Message: Message(
						rel+", which "+otherEntry+" runs, imports "+relPath(m, imp.Path),
						Guidance{
							Design:    "A program beside the service depends on the service's contexts or runtime, so the two are one deployment under two entries",
							Principle: programPrinciple,
							Change:    "Share a wire contract between the programs and keep each program's code its own, or compose the context from an entry of the service",
						},
					)})
					break
				}
			}
		}
	}
	sort.SliceStable(findings, func(i, j int) bool { return findings[i].Position.String() < findings[j].Position.String() })
	return findings
}

func imported(imp graphImport) string {
	if imp.Uses != "" {
		return imp.Path + " and uses " + imp.Uses
	}
	return imp.Path
}

// programsOf returns the packages the entries of the service run and those the other entries run; an entry is a package under cmd that no package under cmd imports, and it is the service's when it or a package under cmd it runs imports a context or a runtime module.
func programsOf(m *project.Model, g graph) programs {
	p := programs{service: map[string]string{}, other: map[string]string{}}
	nested := map[string]bool{}
	var cmds []string
	for path, pkg := range g {
		if m.Role(path).Area != project.AreaCmd {
			continue
		}
		cmds = append(cmds, path)
		for _, imp := range pkg.Imports {
			if m.Role(imp.Path).Area == project.AreaCmd {
				nested[imp.Path] = true
			}
		}
	}
	sort.Strings(cmds)
	for _, entry := range cmds {
		if nested[entry] {
			continue
		}
		everything := func(string) bool { return true }
		reached, into := g.reach(entry, everything), p.service
		if !slices.ContainsFunc(slices.Collect(maps.Keys(reached)), func(path string) bool {
			return m.Role(path).Area == project.AreaCmd && composesService(m, g[path])
		}) {
			reached, into = g.reach(entry, func(path string) bool { return !ownedByService(m.Role(path)) }), p.other
		}
		for path := range reached {
			if _, seen := into[path]; !seen {
				into[path] = relPath(m, entry)
			}
		}
	}
	return p
}

// ownedByService reports whether role is a context or a runtime module, which the service alone runs.
func ownedByService(role project.Role) bool {
	return role.Area == project.AreaBusiness && role.Context != "" || role.Area == project.AreaRuntime
}

func composesService(m *project.Model, pkg *graphFacts) bool {
	return slices.ContainsFunc(pkg.Imports, func(imp graphImport) bool { return ownedByService(m.Role(imp.Path)) })
}

// beyondContract returns the first import of pkg that a wire contract leaves out: a provider, a contract, or a package of the service other than a shared component and another package outside its homes.
func beyondContract(m *project.Model, pkg *graphFacts) (graphImport, bool) {
	for _, imp := range pkg.Imports {
		t := imp.target(m)
		switch t.Role.Area {
		case project.AreaPkg, project.AreaOther:
			continue
		case project.AreaExternal:
			if t.Contract == nil && !t.Is(project.CatLog, project.CatOTel, project.CatContrib, project.CatComponentsRuntime, project.CatSQL, project.CatHTTP,
				project.CatBroker, project.CatConnect, project.CatRPC, project.CatDI, project.CatDatabase, project.CatCache, project.CatKafka, project.CatTaskQueue) {
				continue
			}
		}
		if strings.HasPrefix(imp.Path, m.Module+"/") {
			imp.Path = relPath(m, imp.Path)
		}
		return imp, true
	}
	return graphImport{}, false
}
