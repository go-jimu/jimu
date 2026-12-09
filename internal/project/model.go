package project

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"strings"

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
}

// ErrNoPackages reports patterns that match no package.
var ErrNoPackages = errors.New("the patterns match no packages; pass package patterns such as ./... relative to the current directory")

// ErrNoModule reports that the directory is not inside a Go module.
var ErrNoModule = errors.New("not inside a Go module; run jimu from the service's module root")

// Load reads the packages matching cfg.Patterns and builds the service model.
func Load(ctx context.Context, cfg Config) (*Project, error) {
	mode := packages.NeedName | packages.NeedFiles | packages.NeedCompiledGoFiles | packages.NeedImports |
		packages.NeedSyntax | packages.NeedModule | packages.NeedForTest
	if cfg.Mode >= ModeTypes {
		mode |= packages.NeedTypes | packages.NeedTypesInfo | packages.NeedTypesSizes
	}
	pkgs, err := packages.Load(&packages.Config{
		Context:    ctx,
		Mode:       mode,
		Dir:        cfg.Dir,
		Tests:      true,
		BuildFlags: buildFlags(),
	}, cfg.Patterns...)
	if err != nil {
		return nil, fmt.Errorf("load packages: %w", err)
	}
	if len(pkgs) == 0 {
		return nil, fmt.Errorf("%w: %s", ErrNoPackages, strings.Join(cfg.Patterns, " "))
	}
	m, err := newModel(pkgs)
	if err != nil {
		return nil, err
	}
	if err := m.recogniseContracts(ctx, cfg.Dir, pkgs); err != nil {
		return nil, err
	}
	if m.Artifacts, err = readArtifacts(m.Root); err != nil {
		return nil, fmt.Errorf("read artifacts: %w", err)
	}
	for _, c := range m.Artifacts.capabilities() {
		m.capabilities[c] = true
	}
	p := &Project{Model: m, Packages: analysisUnits(pkgs)}
	packages.Visit(p.Packages, nil, func(pkg *packages.Package) { p.Errors = append(p.Errors, pkg.Errors...) })
	return p, nil
}

func buildFlags() []string {
	return []string{"-tags=" + strings.Join(BuildTags, ",")}
}

func newModel(pkgs []*packages.Package) (*Model, error) {
	m := &Model{
		contracts: map[string]Contract{}, capabilities: map[Capability]bool{}, imported: map[string]bool{},
		contexts: map[string]bool{}, pkgs: map[string]bool{}, names: map[string]string{},
	}
	for _, pkg := range pkgs {
		if pkg.Module != nil && pkg.Module.Main && m.Module == "" {
			m.Module, m.Root = pkg.Module.Path, pkg.Module.Dir
		}
		for _, imp := range pkg.Imports {
			m.addImport(imp.PkgPath)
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
	case role.Area == AreaPkg && role.Sub != "":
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

func (m *Model) recogniseContracts(ctx context.Context, dir string, roots []*packages.Package) error {
	seen := map[string]bool{}
	for _, pkg := range roots {
		if seen[pkg.PkgPath] || pkg.Module == nil || !pkg.Module.Main {
			continue
		}
		seen[pkg.PkgPath] = true
		m.addContract(pkg.PkgPath, pkg.GoFiles)
	}
	var candidates []string
	for path := range m.imported {
		if !seen[path] && !isStandard(path) {
			candidates = append(candidates, path)
		}
	}
	if len(candidates) == 0 {
		return nil
	}
	sort.Strings(candidates)
	deps, err := packages.Load(&packages.Config{
		Context:    ctx,
		Mode:       packages.NeedName | packages.NeedFiles,
		Dir:        dir,
		BuildFlags: buildFlags(),
	}, candidates...)
	if err != nil {
		return fmt.Errorf("load imported packages: %w", err)
	}
	for _, pkg := range deps {
		m.names[pkg.PkgPath] = pkg.Name
		m.addContract(pkg.PkgPath, pkg.GoFiles)
	}
	return nil
}

func (m *Model) addContract(path string, files []string) {
	if c, ok := recogniseContract(files); ok {
		m.contracts[path] = c
	}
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
	return Classify(m.Module, importPath)
}

// Contract returns the contract the package at importPath carries, if it is one.
func (m *Model) Contract(importPath string) (Contract, bool) {
	c, ok := m.contracts[importPath]
	return c, ok
}

// Has reports whether the service uses a capability.
func (m *Model) Has(c Capability) bool {
	return m.capabilities[c]
}

// Uses reports whether the service imports the package of the known symbol registered under name.
func (m *Model) Uses(name string) bool {
	s, ok := LookupSymbol(name)
	return ok && m.imported[s.Path]
}
