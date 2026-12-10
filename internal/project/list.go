package project

import (
	"context"
	"fmt"
	"slices"
	"strings"

	"golang.org/x/tools/go/packages"
)

const listMode = packages.NeedName | packages.NeedFiles | packages.NeedImports | packages.NeedDeps | packages.NeedModule | packages.NeedForTest

// Listing is a service whose packages are listed but not parsed: names, files, imports with their dependencies, and modules.
type Listing struct {
	Model  *Model
	Units  []*packages.Package
	Errors []packages.Error
	cfg    Config
}

// List lists the packages matching cfg.Patterns and their dependencies without reading source, and builds the service model.
func List(ctx context.Context, cfg Config) (*Listing, error) {
	pkgs, err := packages.Load(&packages.Config{
		Context:    ctx,
		Mode:       listMode,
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
	if err := m.recogniseContracts(pkgs); err != nil {
		return nil, err
	}
	if m.Artifacts, err = readArtifacts(m.Root); err != nil {
		return nil, fmt.Errorf("read artifacts: %w", err)
	}
	for _, c := range m.Artifacts.capabilities() {
		m.capabilities[c] = true
	}
	switch m.Database() {
	case MySQL:
		m.capabilities[CapMySQL] = true
	case PostgreSQL:
		m.capabilities[CapPostgreSQL] = true
	}
	if _, old := m.ComponentsBeforeV1(); old {
		for c := range m.capabilities {
			if componentsCapability(c) {
				delete(m.capabilities, c)
			}
		}
	}
	l := &Listing{Model: m, Units: analysisUnits(pkgs), cfg: cfg}
	for _, u := range l.Units {
		l.Errors = append(l.Errors, u.Errors...)
	}
	return l, nil
}

// Parse loads the listed units with the given IDs with syntax and, under ModeTypes, types, and returns them with their errors.
func (l *Listing) Parse(ctx context.Context, ids []string, mode Mode) ([]*packages.Package, []packages.Error, error) {
	want := map[string]bool{}
	for _, id := range ids {
		want[id] = true
	}
	var paths []string
	for _, u := range l.Units {
		if !want[u.ID] {
			continue
		}
		path := u.PkgPath
		if u.ForTest != "" {
			path = u.ForTest
		}
		if !slices.Contains(paths, path) {
			paths = append(paths, path)
		}
	}
	if len(paths) == 0 {
		return nil, nil, nil
	}
	loadMode := packages.NeedName | packages.NeedFiles | packages.NeedCompiledGoFiles | packages.NeedImports |
		packages.NeedSyntax | packages.NeedModule | packages.NeedForTest
	if mode >= ModeTypes {
		loadMode |= packages.NeedTypes | packages.NeedTypesInfo | packages.NeedTypesSizes
	}
	pkgs, err := packages.Load(&packages.Config{
		Context:    ctx,
		Mode:       loadMode,
		Dir:        l.cfg.Dir,
		Tests:      true,
		BuildFlags: buildFlags(),
	}, paths...)
	if err != nil {
		return nil, nil, fmt.Errorf("load packages: %w", err)
	}
	var (
		units []*packages.Package
		errs  []packages.Error
	)
	for _, pkg := range analysisUnits(pkgs) {
		if want[pkg.ID] {
			units = append(units, pkg)
			errs = append(errs, pkg.Errors...)
		}
	}
	return units, errs, nil
}

// MergeErrors joins error lists, keeping the first of each distinct message.
func MergeErrors(lists ...[]packages.Error) []packages.Error {
	seen := map[string]bool{}
	var out []packages.Error
	for _, list := range lists {
		for _, e := range list {
			if !seen[e.Error()] {
				seen[e.Error()] = true
				out = append(out, e)
			}
		}
	}
	return out
}
