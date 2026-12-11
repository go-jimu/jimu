package rules

import (
	"go/token"
	"slices"
	"sort"
	"strings"

	"golang.org/x/tools/go/analysis"

	"github.com/go-jimu/jimu/internal/project"
)

// typeNameFacts records the exported types a domain package or a shared component of internal/pkg declares.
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

// pkgNamesOutsideDomain reports each exported type of a shared component that carries the name of a domain type.
func pkgNamesOutsideDomain(facts []*typeNameFacts) []Finding {
	contexts := map[string][]string{}
	var declared []declaredName
	for _, f := range facts {
		if f == nil {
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
				Design:    "A name of a context's ubiquitous language sits where every domain imports it, so a business concept has a second home and the contexts share one model of it",
				Principle: "each context keeps its own model, and a shared component carries names outside every context's language",
				Change:    "Move the concept into the context that owns it, where other contexts reach it through that context's contract and keep their own type; leave in internal/pkg the generic part under a generic name, such as the arithmetic a domain type wraps",
			},
		)})
	}
	return findings
}
