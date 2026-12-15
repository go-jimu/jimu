package lint

import (
	"context"
	"fmt"
	"go/ast"
	"go/token"
	"go/types"
	"maps"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"slices"
	"strings"
	"sync"

	"golang.org/x/tools/go/analysis"
	"golang.org/x/tools/go/packages"

	"github.com/go-jimu/jimu/internal/project"
	"github.com/go-jimu/jimu/internal/rules"
)

type plan struct {
	model         *project.Model
	rules         map[*analysis.Analyzer]rules.Rule
	facts         map[*analysis.Analyzer]rules.Rule
	roots         []*analysis.Analyzer
	factAnalyzers []*analysis.Analyzer
	factTypes     map[*analysis.Analyzer]map[string]reflect.Type
	globals       []rules.Rule
	byGlobal      map[string]*analysis.Analyzer
}

type unit struct {
	pkg     *packages.Package
	results map[*analysis.Analyzer]any
	diags   []Diagnostic
	err     error
	support bool
}

func newPlan(m *project.Model, active []rules.Rule) *plan {
	pl := &plan{model: m, rules: map[*analysis.Analyzer]rules.Rule{}, facts: map[*analysis.Analyzer]rules.Rule{}, byGlobal: map[string]*analysis.Analyzer{}}
	for _, r := range active {
		var a *analysis.Analyzer
		if r.Analyzer != nil {
			a = r.Analyzer(m)
			pl.rules[a] = r
			pl.roots = append(pl.roots, a)
		}
		if r.Global == nil {
			continue
		}
		pl.globals = append(pl.globals, r)
		if r.Global.Facts != nil {
			a = r.Global.Facts(m)
			pl.roots = append(pl.roots, a)
		}
		if a == nil {
			continue
		}
		pl.facts[a] = r
		pl.byGlobal[r.ID] = a
	}
	pl.factAnalyzers, pl.factTypes = collectFactAnalyzers(pl.roots)
	return pl
}

type outcome struct {
	diags       []Diagnostic
	errors      []packages.Error
	environment []error
	analysed    []string
	cached      []string
	warnings    []string
}

func analyze(ctx context.Context, l *project.Listing, mode project.Mode, pl *plan, st *store, env rules.Env) (*outcome, error) {
	out := &outcome{}
	units := make([]*unit, len(l.Units))
	keys := make([]string, len(l.Units))
	misses := map[string]int{}
	h := newHasher(pl.model)
	fs := newFactStore()
	for i, pkg := range l.Units {
		units[i] = &unit{pkg: pkg, results: map[*analysis.Analyzer]any{}}
		if st != nil {
			if sum, err := h.pkg(pkg); err == nil {
				keys[i] = st.key(pkg.ID, sum)
				if e, ok := st.get(keys[i]); ok && decodeEntry(e, units[i], pl, fs) {
					out.cached = append(out.cached, pkg.ID)
					continue
				}
			}
		}
		misses[pkg.ID] = i
	}
	if len(misses) > 0 && len(pl.roots) > 0 {
		parsed, errs, err := l.Parse(ctx, slices.Collect(maps.Keys(misses)), mode)
		if err != nil {
			return nil, err
		}
		out.errors = errs
		fresh, supportKeys, err := pl.support(ctx, l, mode, st, h, fs)
		if err != nil {
			return nil, err
		}
		for _, pkg := range parsed {
			u := units[misses[pkg.ID]]
			u.pkg = pkg
			fresh = append(fresh, u)
			out.analysed = append(out.analysed, pkg.ID)
		}
		if err := pl.runAll(ctx, fresh, fs); err != nil {
			return nil, err
		}
		if st != nil {
			for _, u := range fresh {
				if len(u.pkg.Errors) > 0 || len(u.pkg.TypeErrors) > 0 {
					continue
				}
				if u.support {
					if key := supportKeys[u.pkg.ID]; key != "" {
						objs, pkgs := fs.snapshot(u.pkg.PkgPath, pl.factAnalyzers)
						st.put(key, &entry{ObjectFacts: objs, PackageFacts: pkgs})
					}
					continue
				}
				if key := keys[misses[u.pkg.ID]]; key != "" {
					e, err := encodeEntry(u, pl, fs)
					if err != nil {
						st.fail(err)
						continue
					}
					st.put(key, e)
				}
			}
			if w := st.warning(); w != "" {
				out.warnings = append(out.warnings, w)
			}
		}
	}
	for _, u := range units {
		out.diags = append(out.diags, u.diags...)
	}
	globals, warnings, envErrs := pl.runGlobals(ctx, units, env)
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	out.environment = envErrs
	out.diags = append(out.diags, globals...)
	out.warnings = append(out.warnings, warnings...)
	slices.Sort(out.analysed)
	slices.Sort(out.cached)
	return out, nil
}

// support returns the service's packages outside the patterns that the fact analyzers still have to run on, with their cache keys, after loading the facts of those the cache holds.
func (pl *plan) support(ctx context.Context, l *project.Listing, mode project.Mode, st *store, h *hasher, fs *factStore) ([]*unit, map[string]string, error) {
	if len(pl.factAnalyzers) == 0 {
		return nil, nil, nil
	}
	keys := map[string]string{}
	var ids []string
	for _, pkg := range l.Support {
		if st != nil {
			if sum, err := h.pkg(pkg); err == nil {
				keys[pkg.ID] = st.factKey(pkg.ID, sum)
				if e, ok := st.get(keys[pkg.ID]); ok {
					fs.load(pkg.PkgPath, e.ObjectFacts, e.PackageFacts)
					continue
				}
			}
		}
		ids = append(ids, pkg.ID)
	}
	parsed, err := l.ParseSupport(ctx, ids, mode)
	if err != nil {
		return nil, nil, err
	}
	units := make([]*unit, len(parsed))
	for i, pkg := range parsed {
		units[i] = &unit{pkg: pkg, results: map[*analysis.Analyzer]any{}, support: true}
	}
	return units, keys, nil
}

func (pl *plan) runAll(ctx context.Context, units []*unit, fs *factStore) error {
	sem := make(chan struct{}, runtime.GOMAXPROCS(0))
	for _, wave := range topoWaves(units) {
		var wg sync.WaitGroup
		for _, u := range wave {
			wg.Add(1)
			go func() {
				defer wg.Done()
				sem <- struct{}{}
				defer func() { <-sem }()
				if ctx.Err() != nil {
					u.err = ctx.Err()
					return
				}
				u.err = pl.run(u, fs)
			}()
		}
		wg.Wait()
		for _, u := range wave {
			if u.err != nil {
				return u.err
			}
		}
	}
	return nil
}

func (pl *plan) run(u *unit, fs *factStore) error {
	if len(u.pkg.Syntax) == 0 {
		return nil
	}
	roots := pl.roots
	if u.support {
		roots = pl.factAnalyzers
	}
	for _, a := range roots {
		if err := pl.exec(u, a, fs); err != nil {
			return err
		}
	}
	return nil
}

func (pl *plan) exec(u *unit, a *analysis.Analyzer, fs *factStore) (err error) {
	if _, done := u.results[a]; done {
		return nil
	}
	if len(u.pkg.Errors) > 0 && !a.RunDespiteErrors {
		u.results[a] = nil
		return nil
	}
	for _, req := range a.Requires {
		if err := pl.exec(u, req, fs); err != nil {
			return err
		}
	}
	defer func() {
		if r := recover(); r != nil {
			err = fmt.Errorf("analyzer %s panicked on %s: %v", a.Name, u.pkg.PkgPath, r)
		}
	}()
	rule, isRule := pl.rules[a]
	pass := pl.pass(u, a, fs, func(d analysis.Diagnostic) {
		if isRule {
			diag := pl.diagnostic(u.pkg, rule, d.Pos, d.Message)
			u.diags = append(u.diags, diag)
		}
	})
	res, err := a.Run(pass)
	if err != nil {
		return fmt.Errorf("analyzer %s on %s: %w", a.Name, u.pkg.PkgPath, err)
	}
	u.results[a] = res
	return nil
}

func (pl *plan) pass(u *unit, a *analysis.Analyzer, fs *factStore, report func(analysis.Diagnostic)) *analysis.Pass {
	pkg := u.pkg
	tpkg := pkg.Types
	if tpkg == nil {
		tpkg = types.NewPackage(pkg.PkgPath, pkg.Name)
	}
	resultOf := map[*analysis.Analyzer]any{}
	for _, req := range a.Requires {
		resultOf[req] = u.results[req]
	}
	pass := &analysis.Pass{
		Analyzer:          a,
		Fset:              pkg.Fset,
		Files:             pkg.Syntax,
		OtherFiles:        pkg.OtherFiles,
		IgnoredFiles:      pkg.IgnoredFiles,
		Pkg:               tpkg,
		TypesInfo:         pkg.TypesInfo,
		TypesSizes:        pkg.TypesSizes,
		TypeErrors:        pkg.TypeErrors,
		ResultOf:          resultOf,
		Report:            report,
		ReadFile:          os.ReadFile,
		ImportObjectFact:  func(obj types.Object, ptr analysis.Fact) bool { return fs.importObject(a.Name, obj, ptr) },
		ImportPackageFact: func(p *types.Package, ptr analysis.Fact) bool { return fs.importPackage(a.Name, p, ptr) },
		ExportObjectFact:  func(obj types.Object, fact analysis.Fact) { fs.exportObject(a.Name, tpkg.Path(), obj, fact) },
		ExportPackageFact: func(fact analysis.Fact) { fs.exportPackage(a.Name, tpkg.Path(), fact) },
		AllObjectFacts:    func() []analysis.ObjectFact { return fs.allObjectFacts(a.Name, tpkg, pl.factTypes[a]) },
		AllPackageFacts:   func() []analysis.PackageFact { return fs.allPackageFacts(a.Name, tpkg, pl.factTypes[a]) },
	}
	if pkg.Module != nil {
		pass.Module = &analysis.Module{Path: pkg.Module.Path, Version: pkg.Module.Version, GoVersion: pkg.Module.GoVersion}
	}
	return pass
}

func (pl *plan) diagnostic(pkg *packages.Package, r rules.Rule, pos token.Pos, msg string) Diagnostic {
	position := pkg.Fset.Position(pos)
	d := Diagnostic{
		Rule:     r.ID,
		Severity: r.Severity,
		File:     pl.relative(position.Filename),
		Line:     position.Line,
		Column:   position.Column,
		Message:  msg,
		Symbol:   enclosingSymbol(pkg.Syntax, pos),
	}
	return d
}

func (pl *plan) relative(file string) string {
	rel, err := filepath.Rel(pl.model.Root, file)
	if err != nil || strings.HasPrefix(rel, "..") {
		return filepath.ToSlash(file)
	}
	return filepath.ToSlash(rel)
}

func (pl *plan) runGlobals(ctx context.Context, units []*unit, env rules.Env) ([]Diagnostic, []string, []error) {
	var (
		diags    []Diagnostic
		warnings []string
		envErrs  []error
	)
	for _, r := range pl.globals {
		var findings []rules.Finding
		if r.Global.Run != nil {
			findings = r.Global.Run(pl.model, pl.factsOf(r, units))
		}
		if r.Global.Command != nil {
			found, warned, err := r.Global.Command(ctx, env)
			if err != nil {
				envErrs = append(envErrs, fmt.Errorf("%s: %w", r.ID, err))
				continue
			}
			findings = append(findings, found...)
			warnings = append(warnings, warned...)
		}
		for _, f := range findings {
			diags = append(diags, pl.globalDiagnostic(r, f))
		}
	}
	return diags, warnings, envErrs
}

func (pl *plan) factsOf(r rules.Rule, units []*unit) []any {
	a, ok := pl.byGlobal[r.ID]
	if !ok {
		return nil
	}
	var facts []any
	for _, u := range units {
		if res, ok := u.results[a]; ok {
			facts = append(facts, res)
		}
	}
	return facts
}

func (pl *plan) globalDiagnostic(r rules.Rule, f rules.Finding) Diagnostic {
	return Diagnostic{
		Rule:     r.ID,
		Severity: r.Severity,
		File:     pl.relative(f.Position.Filename),
		Line:     f.Position.Line,
		Column:   f.Position.Column,
		Message:  f.Message,
		Table:    f.Table,
		See:      f.See,
	}
}

func enclosingSymbol(files []*ast.File, pos token.Pos) string {
	for _, f := range files {
		if pos < f.FileStart || pos > f.FileEnd {
			continue
		}
		for _, decl := range f.Decls {
			fd, ok := decl.(*ast.FuncDecl)
			if !ok || pos < fd.Pos() || pos > fd.End() {
				continue
			}
			if fd.Recv == nil || len(fd.Recv.List) == 0 {
				return fd.Name.Name
			}
			return rules.ReceiverName(fd.Recv.List[0].Type) + "." + fd.Name.Name
		}
	}
	return ""
}
