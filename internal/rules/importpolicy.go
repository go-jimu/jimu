package rules

import (
	"go/ast"
	"path/filepath"
	"slices"
	"sort"
	"strconv"
	"strings"

	"golang.org/x/tools/go/analysis"

	"github.com/go-jimu/jimu/internal/project"
)

// Source is the importing side of an import edge: the package and the file holding the import.
type Source struct {
	Path string
	Rel  string
	Role project.Role
	File string
	Test bool
}

// Target is the imported side of an import edge, classified by the project model.
type Target struct {
	Path       string
	Role       project.Role
	Categories []project.Category
	Contract   *project.Contract
}

// Is reports whether the target belongs to any of the categories.
func (t Target) Is(cats ...project.Category) bool {
	for _, c := range cats {
		if slices.Contains(t.Categories, c) {
			return true
		}
	}
	return false
}

// importRow is one row of the import policy table: edges matching from and to are reported.
type importRow struct {
	from  func(Source) bool
	to    func(Source, Target) bool
	tests bool
	found func(Source, Target) string
	guide func(Source, Target) Guidance
	Guidance
}

// packageRow is a row about the importing package itself, reported once at its package clause.
type packageRow struct {
	match func(Source) bool
	found func(Source) string
	Guidance
}

func (r importRow) message(s Source, t Target) string {
	found := s.Rel + " imports " + t.Path
	if r.found != nil {
		found = r.found(s, t)
	}
	g := r.Guidance
	if r.guide != nil {
		g = r.guide(s, t)
	}
	return Message(found, g)
}

func importPolicy(id, doc string, rows []importRow, pkgRows []packageRow) func(*project.Model) *analysis.Analyzer {
	return func(m *project.Model) *analysis.Analyzer {
		return &analysis.Analyzer{
			Name:             analyzerName(id),
			Doc:              doc,
			RunDespiteErrors: true,
			Run: func(pass *analysis.Pass) (any, error) {
				runImportPolicy(pass, m, rows, pkgRows)
				return nil, nil
			},
		}
	}
}

func runImportPolicy(pass *analysis.Pass, m *project.Model, rows []importRow, pkgRows []packageRow) {
	pkgPath := strings.TrimSuffix(pass.Pkg.Path(), "_test")
	role := m.Role(pkgPath)
	if role.Area == project.AreaExternal || strings.HasSuffix(pkgPath, ".test") {
		return
	}
	rel := strings.TrimPrefix(strings.TrimPrefix(pkgPath, m.Module), "/")
	if rel == "" {
		rel = "."
	}
	files := sortedFiles(pass)
	checked := false
	for _, f := range files {
		name := pass.Fset.Position(f.Package).Filename
		if !inside(m.Root, name) {
			continue
		}
		src := Source{Path: pkgPath, Rel: rel, Role: role, File: filepath.Base(name), Test: strings.HasSuffix(name, "_test.go")}
		if !src.Test && !checked {
			checked = checkPackage(pass, f, src, pkgRows)
		}
		for _, spec := range f.Imports {
			path, err := strconv.Unquote(spec.Path.Value)
			if err != nil {
				continue
			}
			checkImport(pass, spec, src, target(m, path), rows)
		}
	}
}

func checkPackage(pass *analysis.Pass, f *ast.File, src Source, rows []packageRow) bool {
	for _, r := range rows {
		if r.match(src) {
			pass.Reportf(f.Name.Pos(), "%s", Message(r.found(src), r.Guidance))
			return true
		}
	}
	return len(rows) > 0
}

func checkImport(pass *analysis.Pass, spec *ast.ImportSpec, src Source, t Target, rows []importRow) {
	for _, r := range rows {
		if src.Test && !r.tests {
			continue
		}
		if r.from(src) && r.to(src, t) {
			pass.Reportf(spec.Path.Pos(), "%s", r.message(src, t))
			return
		}
	}
}

func target(m *project.Model, path string) Target {
	t := Target{Path: path, Role: m.Role(path), Categories: project.Categorize(path)}
	if c, ok := m.Contract(path); ok {
		t.Contract = &c
	}
	return t
}

func inside(root, file string) bool {
	rel, err := filepath.Rel(root, file)
	return err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))
}

func sortedFiles(pass *analysis.Pass) []*ast.File {
	files := slices.Clone(pass.Files)
	sort.Slice(files, func(i, j int) bool {
		return pass.Fset.Position(files[i].Package).Filename < pass.Fset.Position(files[j].Package).Filename
	})
	return files
}
