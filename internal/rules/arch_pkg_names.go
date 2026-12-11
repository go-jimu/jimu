package rules

import (
	"go/token"
	"reflect"
	"slices"
	"sort"
	"strings"

	"golang.org/x/tools/go/analysis"

	"github.com/go-jimu/jimu/internal/project"
)

// typeNameFacts records the exported types a domain package or a package of internal/pkg declares.
type typeNameFacts struct {
	Domain []declaredName
	Pkg    []declaredName
}

// declaredName is an exported type name with the context or the internal/pkg package that declares it.
type declaredName struct {
	Name     string
	Owner    string
	Position token.Position
}

// withTypeNames returns the analyzer of rule with the type names of each package as its result.
func withTypeNames(rule func(*project.Model) *analysis.Analyzer) func(*project.Model) *analysis.Analyzer {
	return func(m *project.Model) *analysis.Analyzer {
		a := rule(m)
		check := a.Run
		a.ResultType = reflect.TypeFor[*typeNameFacts]()
		a.Run = func(pass *analysis.Pass) (any, error) {
			if _, err := check(pass); err != nil {
				return nil, err
			}
			return typeNames(pass, m), nil
		}
		return a
	}
}

func typeNames(pass *analysis.Pass, m *project.Model) *typeNameFacts {
	f := &typeNameFacts{}
	role := m.Role(pass.Pkg.Path())
	domain := role.Area == project.AreaBusiness && role.Layer == project.LayerDomain
	if !domain && role.Area != project.AreaPkg || isTestSupport(pass.Pkg) || strings.HasSuffix(pass.Pkg.Path(), "_test") {
		return f
	}
	for _, ts := range typeSpecs(productionFiles(pass)) {
		if !ts.Name.IsExported() {
			continue
		}
		name := declaredName{Name: ts.Name.Name, Position: pass.Fset.Position(ts.Name.Pos())}
		if domain {
			name.Owner = role.Context
			f.Domain = append(f.Domain, name)
		} else {
			name.Owner = project.PkgDir + "/" + role.Sub
			f.Pkg = append(f.Pkg, name)
		}
	}
	return f
}

func runPkgNamesOutsideDomain(_ *project.Model, facts []any) []Finding {
	contexts := map[string][]string{}
	var declared []declaredName
	for _, fact := range facts {
		f, ok := fact.(*typeNameFacts)
		if !ok {
			continue
		}
		for _, d := range f.Domain {
			if !slices.Contains(contexts[d.Name], d.Owner) {
				contexts[d.Name] = append(contexts[d.Name], d.Owner)
			}
		}
		declared = append(declared, f.Pkg...)
	}
	var findings []Finding
	for _, d := range declared {
		owners := contexts[d.Name]
		if len(owners) == 0 {
			continue
		}
		sort.Strings(owners)
		findings = append(findings, Finding{Position: d.Position, Message: Message(
			d.Owner+" declares "+d.Name+", a name the domain of "+strings.Join(owners, ", ")+" declares too",
			Guidance{
				Design:    "The name belongs to a context's ubiquitous language, so a business concept sits where every context imports it and the contexts share one model of it",
				Principle: "each context keeps its own model, and internal/pkg holds generic code, which a service of any other business could use unchanged",
				Change:    "Move the concept into the context that owns it, where other contexts reach it through that context's contract and keep their own type; leave in internal/pkg the generic part under a generic name, such as the arithmetic a domain type wraps",
			},
		)})
	}
	sort.Slice(findings, func(i, j int) bool { return findings[i].Position.String() < findings[j].Position.String() })
	return findings
}
