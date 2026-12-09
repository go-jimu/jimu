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
						Target: "The context's module file declares var Module = fx.Module(\"" + module + "\", ...)",
						Change: "declare Module there with the context's fx.Provide and fx.Invoke options",
					})
				}
				return
			}
		}
		reportAt(pass, files[0].Name.Pos(), "context "+role.Context+" has no "+role.Context+".go", Guidance{
			Target: "Each context wires itself in internal/business/" + role.Context + "/" + role.Context + ".go",
			Change: "create " + role.Context + ".go declaring var Module = fx.Module(\"" + module + "\", ...)",
		})
	case role.Layer == project.LayerApplication && role.Sub == "":
		checkContextRootExists(pass, m, role, files[0])
		for _, f := range files {
			if fileName(pass, f) == "application.go" {
				return
			}
		}
		reportAt(pass, files[0].Name.Pos(), "package application of context "+role.Context+" has no application.go", Guidance{
			Target: "A context's application package declares its Application type and constructor in application.go",
			Change: "move the Application type and NewApplication into application.go",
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
		Target: "Each context wires itself in internal/business/" + role.Context + "/" + role.Context + ".go",
		Change: "create " + role.Context + ".go declaring var Module = fx.Module(\"business." + role.Context + "\", ...)",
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
				Target: "Every handler reaches its registration function (Register*Handler or Bind) through fx.Invoke in " + role.Context + ".go",
				Change: "add an fx.Invoke that takes the handler and passes it to its Register*Handler or Bind call",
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
	ID:        "lifecycle/last-in-fx-options",
	Checks:    "the entry's `Lifecycle` module comes after every capability and context module",
	Severity:  SeverityError,
	Stage:     StageExperimental,
	Mechanism: MechCustom,
	Cost:      CostSyntax,
	Scope:     ScopePackage,
	Analyzer:  customRule("lifecycle/last-in-fx-options", "Lifecycle starts after every module binds its handlers.", checkLifecycleLast),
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
						Target: "The entry lists pkg.Lifecycle after every module in its fx options, so every handler is bound before the runtimes start",
						Change: "move pkg.Lifecycle after " + types.ExprString(arg),
					})
					return true
				}
			}
			return true
		})
	}
}
