package rules

import (
	"go/ast"
	"go/types"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	"golang.org/x/tools/go/analysis"

	"github.com/go-jimu/jimu/internal/project"
)

const fxPath = "go.uber.org/fx"

const modulePrinciple = "a bounded context composes itself in its module (<ctx>.go)"

var contextModuleShape = Rule{
	ID:        "wiring/context-module-shape",
	Checks:    "each context has `<ctx>.go` exposing `fx.Module(\"business.<ctx>\", ...)`, and `application.go` when it has `application/`",
	Severity:  SeverityError,
	Stage:     StageExperimental,
	Mechanism: MechCustom,
	Cost:      CostSyntax,
	Scope:     ScopePackage,
	Analyzer:  customRule("wiring/context-module-shape", "Every context has its module file.", checkContextModuleShape),
}

func checkContextModuleShape(pass *analysis.Pass, m *project.Model, role project.Role) {
	files := productionFiles(pass)
	if role.Context == "" || len(files) == 0 {
		return
	}
	module := "business." + role.Context
	switch {
	case role.Layer == project.LayerRoot:
		for _, f := range files {
			if fileName(pass, f) == role.Context+".go" {
				if !declaresModule(f, module) {
					reportAt(pass, f.Name.Pos(), role.Context+".go declares no fx.Module named "+module, Guidance{
						Design:    "The module file has drifted from the generated shape, so the context lacks its single composition point",
						Principle: modulePrinciple,
						Change:    "Declare var Module = fx.Module(\"" + module + "\", ...) there with the context's fx.Provide and fx.Invoke options, as jimu add generates it",
					})
				}
				return
			}
		}
		reportAt(pass, files[0].Name.Pos(), "context "+role.Context+" has no "+role.Context+".go", Guidance{
			Design:    "The context's module file is missing, so the context lacks its single composition point",
			Principle: modulePrinciple,
			Change:    "Create internal/business/" + role.Context + "/" + role.Context + ".go declaring var Module = fx.Module(\"" + module + "\", ...), as jimu add generates it",
		})
	case role.Layer == project.LayerApplication && role.Sub == "":
		checkContextRootExists(pass, m, role, files[0])
		for _, f := range files {
			if fileName(pass, f) == "application.go" {
				return
			}
		}
		reportAt(pass, files[0].Name.Pos(), "package application of context "+role.Context+" has no application.go", Guidance{
			Design:    "The application package has drifted from the generated shape, so its use cases lack a visible entry",
			Principle: "a context's application layer exposes its use cases through one Application type",
			Change:    "Declare the Application type and NewApplication in application.go, following the generated code",
		})
	default:
		checkContextRootExists(pass, m, role, files[0])
	}
}

func declaresModule(f *ast.File, module string) bool {
	imports := importNames(f)
	for _, d := range f.Decls {
		gd, ok := d.(*ast.GenDecl)
		if !ok {
			continue
		}
		for _, spec := range gd.Specs {
			vs, ok := spec.(*ast.ValueSpec)
			if !ok {
				continue
			}
			for _, v := range vs.Values {
				call, ok := ast.Unparen(v).(*ast.CallExpr)
				if ok && isPkgCall(imports, call, fxPath, "Module") && len(call.Args) > 0 {
					if name, ok := stringLit(call.Args[0]); ok && name == module {
						return true
					}
				}
			}
		}
	}
	return false
}

func checkContextRootExists(pass *analysis.Pass, m *project.Model, role project.Role, first *ast.File) {
	ctxDir := filepath.Join(m.Root, "internal", "business", role.Context)
	if hasGoFile(ctxDir) {
		return
	}
	var dirs []string
	_ = filepath.WalkDir(ctxDir, func(p string, d os.DirEntry, err error) error {
		if err == nil && d.IsDir() && hasGoFile(p) {
			dirs = append(dirs, p)
		}
		return nil
	})
	sort.Strings(dirs)
	if len(dirs) == 0 || dirs[0] != filepath.Dir(pass.Fset.Position(first.Package).Filename) {
		return
	}
	reportAt(pass, first.Name.Pos(), "context "+role.Context+" has no root package", Guidance{
		Design:    "The context's root package is missing, so the context lacks its single composition point",
		Principle: modulePrinciple,
		Change:    "Create internal/business/" + role.Context + "/" + role.Context + ".go declaring var Module = fx.Module(\"business." + role.Context + "\", ...), as jimu add generates it",
	})
}

func hasGoFile(dir string) bool {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return false
	}
	for _, e := range entries {
		if !e.IsDir() && strings.HasSuffix(e.Name(), ".go") && !strings.HasSuffix(e.Name(), "_test.go") {
			return true
		}
	}
	return false
}

var handlersBoundInModule = Rule{
	ID:        "wiring/handlers-bound-in-module",
	Checks:    "every eventhandler, messagehandler, taskhandler and connectrpc handler reaches its registration function (`Register*Handler`, `Bind`) through `fx.Invoke` in `<context>.go`; `fx.Provide` alone leaves it unbound",
	Severity:  SeverityError,
	Stage:     StageExperimental,
	Mechanism: MechCustom,
	Cost:      CostTypes,
	Scope:     ScopePackage,
	Analyzer:  customRule("wiring/handlers-bound-in-module", "Every provided handler is bound.", checkHandlersBound),
}

var handlerRegistration = regexp.MustCompile(`^(Register\w*Handler|Bind)$`)

type providedHandler struct {
	arg    ast.Expr
	name   string
	result types.Type
}

func checkHandlersBound(pass *analysis.Pass, m *project.Model, role project.Role) {
	if role.Layer != project.LayerRoot || role.Context == "" || pass.TypesInfo == nil {
		return
	}
	files := productionFiles(pass)
	var provided []providedHandler
	var bound []types.Type
	for _, f := range files {
		ast.Inspect(f, func(n ast.Node) bool {
			call, ok := n.(*ast.CallExpr)
			if !ok {
				return true
			}
			switch callee := calleeOf(pass.TypesInfo, call); {
			case isSymbol(callee, "fx.Provide"):
				provided = append(provided, providedHandlers(pass, m, call.Args)...)
			case isSymbol(callee, "fx.Invoke"):
				for _, arg := range call.Args {
					bound = append(bound, boundTypes(pass, files, arg)...)
				}
			}
			return true
		})
	}
	for _, p := range provided {
		if !containsType(bound, p.result) {
			reportAt(pass, p.arg.Pos(), p.name+" is provided, and no fx.Invoke passes its handler to a registration function", Guidance{
				Design:    "The handler is provided and left unbound, so its route or subscription stays inactive",
				Principle: modulePrinciple + ", binding every handler it provides",
				Change:    "Add an fx.Invoke in " + role.Context + ".go that passes the handler to its Register*Handler or Bind call, as the generated handlers are bound",
			})
		}
	}
}

func providedHandlers(pass *analysis.Pass, m *project.Model, args []ast.Expr) []providedHandler {
	var out []providedHandler
	for _, arg := range args {
		fn, ok := referencedFunc(pass.TypesInfo, arg)
		if !ok || fn.Pkg() == nil || !strings.HasPrefix(fn.Name(), "New") || !isHandlerPackage(m.Role(fn.Pkg().Path())) {
			continue
		}
		sig := fn.Signature()
		if sig.Results().Len() == 0 {
			continue
		}
		out = append(out, providedHandler{arg: arg, name: fn.Pkg().Name() + "." + fn.Name(), result: sig.Results().At(0).Type()})
	}
	return out
}

func referencedFunc(info *types.Info, expr ast.Expr) (*types.Func, bool) {
	var id *ast.Ident
	switch e := ast.Unparen(expr).(type) {
	case *ast.Ident:
		id = e
	case *ast.SelectorExpr:
		id = e.Sel
	default:
		return nil, false
	}
	fn, ok := info.Uses[id].(*types.Func)
	return fn, ok
}

func boundTypes(pass *analysis.Pass, files []*ast.File, arg ast.Expr) []types.Type {
	var body *ast.BlockStmt
	switch e := ast.Unparen(arg).(type) {
	case *ast.FuncLit:
		body = e.Body
	default:
		if fn, ok := referencedFunc(pass.TypesInfo, e); ok {
			for _, fd := range funcDecls(files) {
				if pass.TypesInfo.Defs[fd.Name] == fn {
					body = fd.Body
				}
			}
		}
	}
	if body == nil {
		return nil
	}
	var out []types.Type
	ast.Inspect(body, func(n ast.Node) bool {
		call, ok := n.(*ast.CallExpr)
		if !ok {
			return true
		}
		callee := calleeOf(pass.TypesInfo, call)
		if callee == nil || !handlerRegistration.MatchString(callee.Name()) {
			return true
		}
		for _, a := range call.Args {
			ast.Inspect(a, func(n ast.Node) bool {
				if e, ok := n.(ast.Expr); ok {
					if t := pass.TypesInfo.TypeOf(e); t != nil {
						out = append(out, t)
					}
				}
				return true
			})
		}
		return true
	})
	return out
}

func containsType(ts []types.Type, t types.Type) bool {
	for _, c := range ts {
		if types.Identical(c, t) {
			return true
		}
	}
	return false
}

var lastInFxOptions = Rule{
	ID:          "lifecycle/last-in-fx-options",
	Engineering: true,
	Checks:      "the entry's `Lifecycle` module comes after every capability and context module",
	Severity:    SeverityError,
	Stage:       StageExperimental,
	Mechanism:   MechCustom,
	Cost:        CostSyntax,
	Scope:       ScopePackage,
	Analyzer:    customRule("lifecycle/last-in-fx-options", "Lifecycle starts after every module binds its handlers.", checkLifecycleLast),
}

func checkLifecycleLast(pass *analysis.Pass, m *project.Model, role project.Role) {
	if role.Area != project.AreaCmd {
		return
	}
	pkgPath := m.Module + "/internal/pkg"
	for _, f := range productionFiles(pass) {
		imports := importNames(f)
		ast.Inspect(f, func(n ast.Node) bool {
			call, ok := n.(*ast.CallExpr)
			if !ok || !isPkgCall(imports, call, fxPath, "Options", "New") {
				return true
			}
			var lifecycle ast.Expr
			for _, arg := range call.Args {
				p, name, ok := selectorOf(imports, arg)
				switch {
				case ok && p == pkgPath && name == "Lifecycle":
					lifecycle = arg
				case ok && lifecycle != nil && strings.HasSuffix(name, "Module"):
					reportAt(pass, lifecycle.Pos(), "pkg.Lifecycle comes before "+types.ExprString(arg), Guidance{
						Design: "The entry lists pkg.Lifecycle after every module, so every handler is bound before the runtimes start",
						Change: "Place pkg.Lifecycle after " + types.ExprString(arg),
					})
					return true
				}
			}
			return true
		})
	}
}
