package rules

import (
	"go/ast"
	"go/token"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"

	"golang.org/x/tools/go/analysis"

	"github.com/go-jimu/jimu/internal/project"
)

// graphFacts records the imports of a package's production files, for the rules that follow imports across packages.
type graphFacts struct {
	Path    string
	Package token.Position
	Imports []graphImport
}

// graphImport is one import of a production file; Uses names the first symbol the file uses that is no value of a package that holds values beside code that does IO, and Values marks a file that uses the values alone.
type graphImport struct {
	Path     string
	File     string
	Position token.Position
	Uses     string
	Values   bool
}

var graphAnalyzer = &analysis.Analyzer{
	Name:             "jimu_import_graph",
	Doc:              "Records the imports of each package's production files.",
	ResultType:       reflect.TypeFor[*graphFacts](),
	RunDespiteErrors: true,
	Run: func(pass *analysis.Pass) (any, error) {
		return graphOf(pass), nil
	},
}

func graphOf(pass *analysis.Pass) *graphFacts {
	facts := &graphFacts{Path: strings.TrimSuffix(pass.Pkg.Path(), "_test")}
	if strings.HasSuffix(pass.Pkg.Path(), "_test") {
		return facts
	}
	for _, f := range productionFiles(pass) {
		if !facts.Package.IsValid() {
			facts.Package = pass.Fset.Position(f.Name.Pos())
		}
		file := filepath.Base(pass.Fset.Position(f.Package).Filename)
		for _, spec := range f.Imports {
			path, err := strconv.Unquote(spec.Path.Value)
			if err != nil {
				continue
			}
			imp := graphImport{Path: path, File: file, Position: pass.Fset.Position(spec.Path.Pos())}
			if project.HoldsValues(path) && pass.TypesInfo != nil && (spec.Name == nil || spec.Name.Name != "_") {
				imp.Uses = behaviourOf(pass, []*ast.File{f}, path)
				imp.Values = imp.Uses == ""
			}
			facts.Imports = append(facts.Imports, imp)
		}
	}
	return facts
}

// graph is the service's packages by import path, each with the imports of its production files.
type graph map[string]*graphFacts

// graphFrom joins the facts of each package's variants, which list the same production files.
func graphFrom(facts []*graphFacts) graph {
	g := graph{}
	for _, f := range facts {
		if f == nil || !f.Package.IsValid() {
			continue
		}
		if _, seen := g[f.Path]; !seen {
			g[f.Path] = f
		}
	}
	return g
}

// target returns the package imp names as the importing file uses it.
func (imp graphImport) target(m *project.Model) Target {
	t := target(m, imp.Path)
	t.Uses = imp.Uses
	if imp.Values {
		t.Categories = nil
	}
	return t
}

// reach returns the packages of g that from imports, itself included, through any number of imports; it follows the imports of the packages follow accepts.
func (g graph) reach(from string, follow func(path string) bool) map[string]bool {
	seen := map[string]bool{}
	queue := []string{from}
	for len(queue) > 0 {
		path := queue[0]
		queue = queue[1:]
		if seen[path] || g[path] == nil {
			continue
		}
		seen[path] = true
		if !follow(path) {
			continue
		}
		for _, imp := range g[path].Imports {
			queue = append(queue, imp.Path)
		}
	}
	return seen
}

func relPath(m *project.Model, path string) string {
	rel := strings.TrimPrefix(strings.TrimPrefix(path, m.Module), "/")
	if rel == "" {
		return "."
	}
	return rel
}
