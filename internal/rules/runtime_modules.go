package rules

import (
	"go/ast"
	"go/token"
	"maps"
	"reflect"
	"slices"
	"strconv"
	"strings"

	"golang.org/x/tools/go/analysis"

	"github.com/go-jimu/jimu/internal/project"
)

var runtimeModules = Rule{
	ID:        "arch/runtime-modules",
	Kind:      KindDesign,
	Checks:    "each top-level package of `internal/pkg/runtime` is a runtime module: it exports a `Module` that an entry under `cmd` composes, in its own package or in one it imports; `arch/no-generic-package-names` reports one with a generic name and without a `Module`",
	Severity:  SeverityError,
	Mechanism: MechCustom,
	Cost:      CostTypes,
	Scope:     ScopeGlobal,
	Global:    joinGlobal(moduleAnalyzer, checkPkgRuntimeModules),
}

// moduleFacts records a package's exported Module, the Module values its production files reference and the packages they import.
type moduleFacts struct {
	Path    string
	Package token.Position
	Module  token.Position
	Refs    []string
	Imports []string
}

var moduleAnalyzer = &analysis.Analyzer{
	Name:       "jimu_runtime_modules",
	Doc:        "Records each package's exported Module and the Module values it composes.",
	ResultType: reflect.TypeFor[*moduleFacts](),
	Run: func(pass *analysis.Pass) (any, error) {
		facts := &moduleFacts{Path: strings.TrimSuffix(pass.Pkg.Path(), "_test")}
		if obj := pass.Pkg.Scope().Lookup("Module"); obj != nil && obj.Exported() {
			facts.Module = pass.Fset.Position(obj.Pos())
		}
		refs, imports := map[string]bool{}, map[string]bool{}
		for _, f := range productionFiles(pass) {
			if !facts.Package.IsValid() {
				facts.Package = pass.Fset.Position(f.Name.Pos())
			}
			for _, spec := range f.Imports {
				if path, err := strconv.Unquote(spec.Path.Value); err == nil {
					imports[path] = true
				}
			}
			ast.Inspect(f, func(n ast.Node) bool {
				id, ok := n.(*ast.Ident)
				if !ok || id.Name != "Module" || pass.TypesInfo == nil {
					return true
				}
				if obj := pass.TypesInfo.Uses[id]; obj != nil && obj.Pkg() != nil && obj.Parent() == obj.Pkg().Scope() {
					refs[obj.Pkg().Path()] = true
				}
				return true
			})
		}
		facts.Refs = slices.Sorted(maps.Keys(refs))
		facts.Imports = slices.Sorted(maps.Keys(imports))
		return facts, nil
	},
}

const runtimeModulePrinciple = "internal/pkg/runtime is runtime that every context shares, made of modules an entry composes"

func checkPkgRuntimeModules(m *project.Model, facts []any) []Finding {
	pkgs, composed, hasEntry := composedModules(m, facts)
	var out []Finding
	for _, path := range slices.Sorted(maps.Keys(pkgs)) {
		mf := pkgs[path]
		role := m.Role(path)
		if role.Area != project.AreaRuntime || strings.Contains(role.Sub, "/") || !mf.Module.IsValid() && genericNames[role.Sub] {
			continue
		}
		rel := strings.TrimPrefix(strings.TrimPrefix(path, m.Module), "/")
		switch {
		case !mf.Module.IsValid():
			out = append(out, Finding{Position: mf.Package, Message: Message(rel+" exports no Module", Guidance{
				Design:    "The package sits in the shared runtime without a module, so its runtime role is unclear and every entry leaves it out",
				Principle: runtimeModulePrinciple,
				Change:    "Export a Module that provides the package's runtime and compose it from runtime.Module or the entry, or move a component that starts nothing to internal/pkg beside the runtime, a client of another system to internal/pkg/clients, and a business concept to the context that owns it",
			})})
		case hasEntry && !composed[path]:
			out = append(out, Finding{Position: mf.Module, Message: Message(rel+".Module is composed by no entry under cmd", Guidance{
				Design:    "The runtime module is declared and left out of every entry, so the process runs without it",
				Principle: runtimeModulePrinciple,
				Change:    "Compose " + rel + ".Module in the entry's fx options or in a module the entry composes, or delete the package",
			})})
		}
	}
	return out
}

// composedModules returns each package's module facts, the packages whose Module an entry under cmd or a package it imports references, and whether the service has an entry.
func composedModules(m *project.Model, facts []any) (map[string]*moduleFacts, map[string]bool, bool) {
	pkgs := map[string]*moduleFacts{}
	var entries []string
	for _, f := range facts {
		mf, ok := f.(*moduleFacts)
		if !ok || mf == nil || !mf.Package.IsValid() {
			continue
		}
		if prev, seen := pkgs[mf.Path]; seen {
			mf = mergeModuleFacts(prev, mf)
		}
		pkgs[mf.Path] = mf
		if m.Role(mf.Path).Area == project.AreaCmd {
			entries = append(entries, mf.Path)
		}
	}
	composed, reached := map[string]bool{}, map[string]bool{}
	queue := append([]string(nil), entries...)
	for len(queue) > 0 {
		next := pkgs[queue[0]]
		queue = queue[1:]
		if next == nil || reached[next.Path] {
			continue
		}
		reached[next.Path] = true
		for _, r := range next.Refs {
			composed[r] = true
		}
		queue = append(queue, next.Imports...)
	}
	return pkgs, composed, len(entries) > 0
}

func mergeModuleFacts(a, b *moduleFacts) *moduleFacts {
	merged := *a
	if !merged.Module.IsValid() {
		merged.Module = b.Module
	}
	refs := map[string]bool{}
	for _, r := range append(append([]string(nil), a.Refs...), b.Refs...) {
		refs[r] = true
	}
	merged.Refs = slices.Sorted(maps.Keys(refs))
	merged.Imports = slices.Compact(slices.Sorted(slices.Values(append(append([]string(nil), a.Imports...), b.Imports...))))
	return &merged
}
