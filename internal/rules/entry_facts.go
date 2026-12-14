package rules

import (
	"go/ast"
	"go/constant"
	"go/token"
	"go/types"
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
	Aliases    map[string]aliasTarget
	Consumers  []consumer
}

// aliasTarget is the named type an alias declaration stands for.
type aliasTarget struct {
	Pkg  string
	Name string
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

// consumer is a message.Bind call: the handler it binds, its payload type, and the WithKind constant that replaces the payload's kind.
type consumer struct {
	Handler     string
	PayloadPath string
	PayloadName string
	Kind        string
	Pos         token.Position
}

var entryAnalyzer = &analysis.Analyzer{
	Name:       "jimu_entry_facts",
	Doc:        "Records entry Option fields and Module references, Validate methods and message.Bind calls.",
	Run:        collectEntry,
	ResultType: reflect.TypeFor[*entryFacts](),
}

func collectEntry(pass *analysis.Pass) (any, error) {
	f := &entryFacts{Pkg: pass.Pkg.Path(), Validators: map[string]bool{}, Aliases: map[string]aliasTarget{}}
	f.addValidators(pass.Pkg)
	for _, file := range pass.Files {
		if strings.HasSuffix(pass.Fset.Position(file.Pos()).Filename, "_test.go") {
			continue
		}
		imports := fileImports(file)
		f.addBindings(pass, file)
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
			if d, ok := decl.(*ast.GenDecl); ok {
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

// addValidators records the package's types, aliases included, whose values have a Validate() error, declared or promoted.
func (f *entryFacts) addValidators(pkg *types.Package) {
	scope := pkg.Scope()
	for _, name := range scope.Names() {
		tn, ok := scope.Lookup(name).(*types.TypeName)
		if !ok {
			continue
		}
		if n, ok := types.Unalias(tn.Type()).(*types.Named); ok && tn.IsAlias() && n.Obj().Pkg() != nil {
			f.Aliases[name] = aliasTarget{Pkg: n.Obj().Pkg().Path(), Name: n.Obj().Name()}
		}
		obj, _, _ := types.LookupFieldOrMethod(tn.Type(), false, pkg, "Validate")
		if fn, ok := obj.(*types.Func); ok && fn.Signature().Params().Len() == 0 && fn.Signature().Results().Len() == 1 && isErrorType(fn.Signature().Results().At(0).Type()) {
			f.Validators[name] = true
		}
	}
}

func (f *entryFacts) addBindings(pass *analysis.Pass, file *ast.File) {
	ast.Inspect(file, func(n ast.Node) bool {
		call, ok := n.(*ast.CallExpr)
		if !ok || len(call.Args) < 3 || call.Ellipsis.IsValid() || !isSymbol(calleeOf(pass.TypesInfo, call), "message.Bind") {
			return true
		}
		sig, ok := pass.TypesInfo.TypeOf(call.Args[2]).Underlying().(*types.Signature)
		if !ok || sig.Params().Len() != 3 {
			return true
		}
		payload := namedTypeOf(sig.Params().At(2).Type())
		kind, known := bindKind(pass.TypesInfo, call.Args[3:])
		if payload == nil || payload.Obj().Pkg() == nil || !known {
			return true
		}
		handler := types.ExprString(call.Args[2])
		if _, lit := call.Args[2].(*ast.FuncLit); lit {
			handler = "a func literal"
		}
		f.Consumers = append(f.Consumers, consumer{
			Handler: handler, PayloadPath: payload.Obj().Pkg().Path(), PayloadName: payload.Obj().Name(),
			Kind: kind, Pos: pass.Fset.Position(call.Args[2].Pos()),
		})
		return true
	})
}

// bindKind returns the constant a WithKind option sets, "" without one, and false when the kind is computed at runtime.
func bindKind(info *types.Info, opts []ast.Expr) (string, bool) {
	for _, opt := range opts {
		call, ok := ast.Unparen(opt).(*ast.CallExpr)
		if !ok || !isSymbol(calleeOf(info, call), "message.WithKind") || len(call.Args) != 1 {
			continue
		}
		if v := info.Types[call.Args[0]].Value; v != nil && v.Kind() == constant.String {
			return constant.StringVal(v), true
		}
		return "", false
	}
	return "", true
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
		if e, ok := f.(*entryFacts); ok && e != nil {
			out = append(out, e)
		}
	}
	return out
}
