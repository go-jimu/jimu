package project

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"golang.org/x/mod/semver"
	"golang.org/x/tools/go/packages"
)

// Mode is how much of each package Load reads.
type Mode int

// Load modes, from cheapest to most expensive.
const (
	ModeSyntax Mode = iota
	ModeTypes
)

// BuildTags are the build tags every package loads with, so integration tests are checked too.
var BuildTags = []string{"integration"}

// Config selects the packages Load reads.
type Config struct {
	Dir      string
	Patterns []string
	Mode     Mode
}

// Project is a loaded service: the packages to analyse and the facts about the repository.
type Project struct {
	Model    *Model
	Packages []*packages.Package
	Errors   []packages.Error
}

// Model holds the facts about a service that rules share; it is read-only after Load.
type Model struct {
	Module       string
	Root         string
	Artifacts    Artifacts
	contracts    map[string]Contract
	capabilities map[Capability]bool
	imported     map[string]bool
	contexts     map[string]bool
	pkgs         map[string]bool
	names        map[string]string
	modules      map[string]string
}

// ErrNoPackages reports patterns that match no package.
var ErrNoPackages = errors.New("the patterns match no packages; pass package patterns such as ./... relative to the current directory")

// ErrNoModule reports that the directory is not inside a Go module.
var ErrNoModule = errors.New("not inside a Go module; run jimu from the service's module root")

// Load reads the packages matching cfg.Patterns, with syntax and, under ModeTypes, types, and builds the service model.
func Load(ctx context.Context, cfg Config) (*Project, error) {
	l, err := List(ctx, cfg)
	if err != nil {
		return nil, err
	}
	ids := make([]string, len(l.Units))
	for i, u := range l.Units {
		ids[i] = u.ID
	}
	pkgs, errs, err := l.Parse(ctx, ids, cfg.Mode)
	if err != nil {
		return nil, err
	}
	return &Project{Model: l.Model, Packages: pkgs, Errors: MergeErrors(l.Errors, errs)}, nil
}

func buildFlags() []string {
	return []string{"-tags=" + strings.Join(BuildTags, ",")}
}

func newModel(pkgs []*packages.Package) (*Model, error) {
	m := &Model{
		contracts: map[string]Contract{}, capabilities: map[Capability]bool{}, imported: map[string]bool{},
		contexts: map[string]bool{}, pkgs: map[string]bool{}, names: map[string]string{}, modules: map[string]string{},
	}
	for _, pkg := range pkgs {
		if pkg.Module != nil && pkg.Module.Main && m.Module == "" {
			m.Module, m.Root = pkg.Module.Path, pkg.Module.Dir
		}
		for _, imp := range pkg.Imports {
			m.addImport(imp.PkgPath)
			if imp.Module != nil && !imp.Module.Main {
				m.modules[imp.PkgPath] = imp.Module.Path
			}
		}
	}
	if m.Module == "" {
		return nil, ErrNoModule
	}
	for _, pkg := range pkgs {
		m.addLoaded(pkg)
	}
	return m, nil
}

func (m *Model) addLoaded(pkg *packages.Package) {
	if pkg.ForTest == "" && pkg.Name != "" {
		m.names[pkg.PkgPath] = pkg.Name
	}
	role := m.Role(pkg.PkgPath)
	switch {
	case role.Area == AreaBusiness && role.Context != "":
		m.contexts[role.Context] = true
	case role.Area == AreaRuntime && role.Sub != "":
		first, _, _ := strings.Cut(role.Sub, "/")
		m.pkgs[first] = true
	}
}

func (m *Model) addImport(path string) {
	m.imported[path] = true
	for _, c := range capabilitiesOf(path) {
		m.capabilities[c] = true
	}
}

func (m *Model) recogniseContracts(roots []*packages.Package) error {
	listed := map[string]*packages.Package{}
	packages.Visit(roots, nil, func(pkg *packages.Package) {
		if _, ok := listed[pkg.PkgPath]; !ok || pkg.ForTest == "" {
			listed[pkg.PkgPath] = pkg
		}
	})
	seen := map[string]bool{}
	for _, pkg := range roots {
		if seen[pkg.PkgPath] || pkg.Module == nil || !pkg.Module.Main {
			continue
		}
		seen[pkg.PkgPath] = true
		if err := m.addContract(pkg.PkgPath, pkg.GoFiles); err != nil {
			return err
		}
	}
	for path := range m.imported {
		if pkg, ok := listed[path]; ok && !seen[path] && !isStandard(path) {
			m.names[path] = pkg.Name
			if err := m.addContract(path, pkg.GoFiles); err != nil {
				return err
			}
		}
	}
	return nil
}

func (m *Model) addContract(path string, files []string) error {
	c, ok, err := recogniseContract(files)
	if err != nil {
		return fmt.Errorf("recognise the contract in %s: %w", path, err)
	}
	if ok {
		m.contracts[path] = c
	}
	return nil
}

func analysisUnits(pkgs []*packages.Package) []*packages.Package {
	tested := map[string]bool{}
	for _, pkg := range pkgs {
		if isTestVariant(pkg) {
			tested[pkg.PkgPath] = true
		}
	}
	var units []*packages.Package
	for _, pkg := range pkgs {
		switch {
		case strings.HasSuffix(pkg.PkgPath, ".test"):
		case !isTestVariant(pkg) && tested[pkg.PkgPath]:
		default:
			units = append(units, pkg)
		}
	}
	return units
}

func isTestVariant(pkg *packages.Package) bool {
	return pkg.ForTest != "" && pkg.PkgPath == pkg.ForTest || pkg.ID == pkg.PkgPath+" ["+pkg.PkgPath+".test]"
}

func isStandard(path string) bool {
	first, _, _ := strings.Cut(path, "/")
	return !strings.Contains(first, ".")
}

// Role returns the role of the package at importPath.
func (m *Model) Role(importPath string) Role {
	role := Classify(m.Module, importPath)
	if rel, ok := relative(m.Module, strings.TrimSuffix(importPath, "_test")); ok && role.Area == AreaOther && m.Artifacts.inGenRoot(rel) {
		return Role{Area: AreaGen, Sub: strings.TrimPrefix(strings.TrimPrefix(rel, m.Artifacts.GenRoot), "/")}
	}
	return role
}

// Contract returns the contract the package at importPath carries, if it is one.
func (m *Model) Contract(importPath string) (Contract, bool) {
	c, ok := m.contracts[importPath]
	return c, ok
}

// ModuleOf returns the path of the dependency module providing the imported package at importPath, or "" for the standard library and the service's own packages.
func (m *Model) ModuleOf(importPath string) string {
	return m.modules[importPath]
}

// Has reports whether the service uses a capability.
func (m *Model) Has(c Capability) bool {
	return m.capabilities[c]
}

// ComponentsBeforeV1 returns the go.mod requirement of go-jimu components when it selects a version below v1, whose package layout the rules misread.
func (m *Model) ComponentsBeforeV1() (Requirement, bool) {
	for _, r := range m.Artifacts.GoMod.Requires {
		if r.Path == ComponentsModule && semver.Compare(r.Version, "v1.0.0-0") < 0 {
			return r, true
		}
	}
	return Requirement{}, false
}

// Recognises reports whether jimu reads the package at importPath by the layout it knows: a go-jimu components package is unrecognised while go.mod requires components below v1.
func (m *Model) Recognises(importPath string) bool {
	if importPath != ComponentsModule && !strings.HasPrefix(importPath, ComponentsModule+"/") {
		return true
	}
	_, old := m.ComponentsBeforeV1()
	return !old
}

// Categorize returns the dependency categories of the package at importPath, none for a package Recognises rejects.
func (m *Model) Categorize(importPath string) []Category {
	if !m.Recognises(importPath) {
		return nil
	}
	return Categorize(importPath)
}

// Uses reports whether the service imports the package of the known symbol registered under name.
func (m *Model) Uses(name string) bool {
	s, ok := LookupSymbol(name)
	return ok && m.imported[s.Path]
}
