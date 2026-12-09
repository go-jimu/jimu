package lint

import (
	"context"
	"fmt"
	"go/ast"
	"go/token"
	"go/types"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"

	"golang.org/x/tools/go/analysis"
	"golang.org/x/tools/go/packages"

	"github.com/go-jimu/jimu/internal/project"
	"github.com/go-jimu/jimu/internal/rules"
)

type plan struct {
	model    *project.Model
	rules    map[*analysis.Analyzer]rules.Rule
	facts    map[*analysis.Analyzer]rules.Rule
	roots    []*analysis.Analyzer
	globals  []rules.Rule
	byGlobal map[string]*analysis.Analyzer
}

type unit struct {
	pkg     *packages.Package
	results map[*analysis.Analyzer]any
	diags   []Diagnostic
	err     error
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
	return pl
}

func analyze(ctx context.Context, p *project.Project, active []rules.Rule, base string) ([]Diagnostic, []string, error) {
	pl := newPlan(p.Model, active)
	units := make([]*unit, len(p.Packages))
	sem := make(chan struct{}, runtime.GOMAXPROCS(0))
	var wg sync.WaitGroup
	for i, pkg := range p.Packages {
		units[i] = &unit{pkg: pkg, results: map[*analysis.Analyzer]any{}}
		wg.Add(1)
		go func(u *unit) {
			defer wg.Done()
			sem <- struct{}{}
			defer func() { <-sem }()
			if ctx.Err() != nil {
				u.err = ctx.Err()
				return
			}
			u.err = pl.run(u)
		}(units[i])
	}
	wg.Wait()
	var diags []Diagnostic
	for _, u := range units {
		if u.err != nil {
			return nil, nil, u.err
		}
		diags = append(diags, u.diags...)
	}
	globals, warnings, err := pl.runGlobals(ctx, units, base)
	if err != nil {
		return nil, nil, err
	}
	return append(diags, globals...), warnings, nil
}

func (pl *plan) run(u *unit) error {
	if len(u.pkg.Syntax) == 0 {
		return nil
	}
	for _, a := range pl.roots {
		if err := pl.exec(u, a); err != nil {
			return err
		}
	}
	return nil
}

func (pl *plan) exec(u *unit, a *analysis.Analyzer) (err error) {
	if _, done := u.results[a]; done {
		return nil
	}
	if len(u.pkg.Errors) > 0 && !a.RunDespiteErrors {
		u.results[a] = nil
		return nil
	}
	for _, req := range a.Requires {
		if err := pl.exec(u, req); err != nil {
			return err
		}
	}
	defer func() {
		if r := recover(); r != nil {
			err = fmt.Errorf("analyzer %s panicked on %s: %v", a.Name, u.pkg.PkgPath, r)
		}
	}()
	rule, isRule := pl.rules[a]
	pass := pl.pass(u, a, func(d analysis.Diagnostic) {
		if isRule {
			diag := pl.diagnostic(u.pkg, rule, d.Pos, d.Message)
			if rule.Fix {
				diag.edits = fixEdits(u.pkg.Fset, d.SuggestedFixes)
			}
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

func (pl *plan) pass(u *unit, a *analysis.Analyzer, report func(analysis.Diagnostic)) *analysis.Pass {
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
		ImportObjectFact:  func(types.Object, analysis.Fact) bool { return false },
		ImportPackageFact: func(*types.Package, analysis.Fact) bool { return false },
		ExportObjectFact:  func(types.Object, analysis.Fact) {},
		ExportPackageFact: func(analysis.Fact) {},
		AllObjectFacts:    func() []analysis.ObjectFact { return nil },
		AllPackageFacts:   func() []analysis.PackageFact { return nil },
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
		Severity: r.Effective(),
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

func (pl *plan) runGlobals(ctx context.Context, units []*unit, base string) ([]Diagnostic, []string, error) {
	var (
		diags    []Diagnostic
		warnings []string
	)
	for _, r := range pl.globals {
		var findings []rules.Finding
		if r.Global.Run != nil {
			findings = r.Global.Run(pl.model, pl.factsOf(r, units))
		}
		if r.Global.Command != nil {
			found, warned, err := r.Global.Command(ctx, rules.Env{Model: pl.model, Base: base})
			if err != nil {
				return nil, nil, fmt.Errorf("%s: %w", r.ID, err)
			}
			findings = append(findings, found...)
			warnings = append(warnings, warned...)
		}
		for _, f := range findings {
			diags = append(diags, pl.globalDiagnostic(r, f))
		}
	}
	return diags, warnings, nil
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
	severity := r.Effective()
	if f.Severity == rules.SeverityWarning {
		severity = rules.SeverityWarning
	}
	return Diagnostic{
		Rule:     r.ID,
		Severity: severity,
		File:     pl.relative(f.Position.Filename),
		Line:     f.Position.Line,
		Column:   f.Position.Column,
		Message:  f.Message,
		Table:    f.Table,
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
			return receiverName(fd.Recv.List[0].Type) + "." + fd.Name.Name
		}
	}
	return ""
}

func receiverName(expr ast.Expr) string {
	switch e := expr.(type) {
	case *ast.StarExpr:
		return receiverName(e.X)
	case *ast.IndexExpr:
		return receiverName(e.X)
	case *ast.IndexListExpr:
		return receiverName(e.X)
	case *ast.Ident:
		return e.Name
	}
	return ""
}
