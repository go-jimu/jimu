package rules

import (
	"go/ast"
	"go/token"
	"reflect"
	"strconv"
	"strings"

	"golang.org/x/tools/go/analysis"

	"github.com/go-jimu/jimu/internal/project"
)

type entryFacts struct {
	Pkg        string
	Options    []optionField
	Modules    []symbolRef
	Validators map[string]bool
	Consumers  []consumer
}

type importSpec struct {
	Alias string
	Path  string
}

type symbolRef struct {
	Qualifier string
	Name      string
	Imports   []importSpec
	Pos       token.Position
}

type optionField struct {
	Name    string
	Section string
	Type    symbolRef
}

type consumer struct {
	Handler string
	Message symbolRef
	Payload symbolRef
}

var entryAnalyzer = &analysis.Analyzer{
	Name:       "jimu_entry_facts",
	Doc:        "Records entry Option fields and Module references, Validate methods and typed message handlers.",
	Run:        collectEntry,
	ResultType: reflect.TypeFor[*entryFacts](),
}

func collectEntry(pass *analysis.Pass) (any, error) {
	f := &entryFacts{Pkg: pass.Pkg.Path(), Validators: map[string]bool{}}
	for _, file := range pass.Files {
		if strings.HasSuffix(pass.Fset.Position(file.Pos()).Filename, "_test.go") {
			continue
		}
		imports := fileImports(file)
		ref := func(expr ast.Expr) (symbolRef, bool) {
			sel, ok := expr.(*ast.SelectorExpr)
			if !ok {
				return symbolRef{}, false
			}
			x, ok := sel.X.(*ast.Ident)
			if !ok {
				return symbolRef{}, false
			}
			return symbolRef{Qualifier: x.Name, Name: sel.Sel.Name, Imports: imports, Pos: pass.Fset.Position(sel.Pos())}, true
		}
		for _, decl := range file.Decls {
			switch d := decl.(type) {
			case *ast.FuncDecl:
				f.addFunc(d, ref)
			case *ast.GenDecl:
				f.addOption(d, ref)
			}
		}
		if pass.Pkg.Name() == "main" {
			ast.Inspect(file, func(n ast.Node) bool {
				if r, ok := ref(asExpr(n)); ok && r.Name == "Module" {
					f.Modules = append(f.Modules, r)
				}
				return true
			})
		}
	}
	return f, nil
}

func asExpr(n ast.Node) ast.Expr {
	if e, ok := n.(ast.Expr); ok {
		return e
	}
	return nil
}

func fileImports(file *ast.File) []importSpec {
	var out []importSpec
	for _, spec := range file.Imports {
		p, err := strconv.Unquote(spec.Path.Value)
		if err != nil {
			continue
		}
		alias := ""
		if spec.Name != nil {
			alias = spec.Name.Name
		}
		out = append(out, importSpec{Alias: alias, Path: p})
	}
	return out
}

func (f *entryFacts) addFunc(d *ast.FuncDecl, ref func(ast.Expr) (symbolRef, bool)) {
	params := flatParams(d.Type.Params)
	if d.Name.Name == "Validate" && d.Recv != nil && len(d.Recv.List) == 1 && len(params) == 0 && returnsError(d.Type) {
		if id, ok := d.Recv.List[0].Type.(*ast.Ident); ok {
			f.Validators[id.Name] = true
		}
	}
	if len(params) != 3 {
		return
	}
	msg, ok := ref(params[1])
	if !ok || msg.Name != "Message" {
		return
	}
	star, ok := params[2].(*ast.StarExpr)
	if !ok {
		return
	}
	if payload, ok := ref(star.X); ok {
		f.Consumers = append(f.Consumers, consumer{Handler: d.Name.Name, Message: msg, Payload: payload})
	}
}

func flatParams(fields *ast.FieldList) []ast.Expr {
	var out []ast.Expr
	if fields == nil {
		return nil
	}
	for _, field := range fields.List {
		n := max(len(field.Names), 1)
		for range n {
			out = append(out, field.Type)
		}
	}
	return out
}

func returnsError(ft *ast.FuncType) bool {
	if ft.Results == nil || len(ft.Results.List) != 1 || len(ft.Results.List[0].Names) > 1 {
		return false
	}
	id, ok := ft.Results.List[0].Type.(*ast.Ident)
	return ok && id.Name == "error"
}

func (f *entryFacts) addOption(d *ast.GenDecl, ref func(ast.Expr) (symbolRef, bool)) {
	if d.Tok != token.TYPE {
		return
	}
	for _, spec := range d.Specs {
		ts, ok := spec.(*ast.TypeSpec)
		if !ok || ts.Name.Name != "Option" {
			continue
		}
		st, ok := ts.Type.(*ast.StructType)
		if !ok {
			continue
		}
		for _, field := range st.Fields.List {
			if len(field.Names) != 1 {
				continue
			}
			typ, ok := ref(field.Type)
			if !ok {
				continue
			}
			f.Options = append(f.Options, optionField{Name: field.Names[0].Name, Section: yamlKey(field), Type: typ})
		}
	}
}

func yamlKey(field *ast.Field) string {
	if field.Tag == nil {
		return strings.ToLower(field.Names[0].Name)
	}
	raw, err := strconv.Unquote(field.Tag.Value)
	if err != nil {
		return ""
	}
	key, ok := reflect.StructTag(raw).Lookup("yaml")
	if !ok {
		return strings.ToLower(field.Names[0].Name)
	}
	key, _, _ = strings.Cut(key, ",")
	return key
}

func (r symbolRef) resolve(m *project.Model) string {
	for _, imp := range r.Imports {
		name := imp.Alias
		if name == "" {
			name = m.PackageName(imp.Path)
		}
		if name == r.Qualifier {
			return imp.Path
		}
	}
	return ""
}

func entries(facts []any) []*entryFacts {
	var out []*entryFacts
	for _, f := range facts {
		if e, ok := f.(*entryFacts); ok {
			out = append(out, e)
		}
	}
	return out
}
