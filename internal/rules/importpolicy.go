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

// Target is the imported side of an import edge, classified by the project model; Blank marks an import for its side effects, such as a database driver registering itself.
type Target struct {
	Path       string
	Recognised bool
	Blank      bool
	Role       project.Role
	Categories []project.Category
	Contract   *project.Contract
	Foreign    bool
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
	checked := false
	for _, f := range moduleFiles(pass, m) {
		if !f.Test && !checked {
			checked = checkPackage(pass, f.File, f.Source, pkgRows)
		}
		for _, spec := range f.File.Imports {
			path, err := strconv.Unquote(spec.Path.Value)
			if err != nil {
				continue
			}
			t := target(m, path)
			t.Blank = spec.Name != nil && spec.Name.Name == "_"
			checkImport(pass, spec, f.Source, t, rows)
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
	t := Target{Path: path, Role: m.Role(path), Categories: m.Categorize(path), Recognised: m.Recognises(path)}
	if c, ok := m.Contract(path); ok {
		t.Contract = &c
		t.Foreign = c.Conventional() && !m.HasContext(c.Context)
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
