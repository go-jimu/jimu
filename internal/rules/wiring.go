package rules

import (
	"go/ast"
	"go/types"
	"maps"
	"path/filepath"
	"reflect"
	"regexp"
	"slices"
	"strings"

	"golang.org/x/tools/go/analysis"

	"github.com/go-jimu/jimu/internal/project"
)

const fxPath = "go.uber.org/fx"

const modulePrinciple = "a bounded context composes itself in its module, declared in the context's root package"

var contextModuleShape = Rule{
	ID:        "wiring/context-module-shape",
	Kind:      KindDesign,
	Checks:    "each context's root package exposes one `fx.Module(\"business.<ctx>\", ...)` as its `Module`, which an entry under `cmd` composes, in its own package or in one it imports",
	Severity:  SeverityError,
	Mechanism: MechCustom,
	Cost:      CostTypes,
	Scope:     ScopeGlobal,
	Analyzer:  withModuleFacts(customRule("wiring/context-module-shape", "Every context has one module in its root package, composed by an entry.", checkContextModuleShape)),
	Global:    &Global{Run: checkContextModulesComposed},
}

func withModuleFacts(rule func(*project.Model) *analysis.Analyzer) func(*project.Model) *analysis.Analyzer {
	return func(m *project.Model) *analysis.Analyzer {
		a := rule(m)
		return &analysis.Analyzer{
			Name:       a.Name,
			Doc:        a.Doc,
			Requires:   append(append([]*analysis.Analyzer(nil), a.Requires...), moduleAnalyzer),
			ResultType: reflect.TypeFor[*moduleFacts](),
			Run: func(pass *analysis.Pass) (any, error) {
				if _, err := a.Run(pass); err != nil {
					return nil, err
				}
				return pass.ResultOf[moduleAnalyzer], nil
			},
		}
	}
}

func checkContextModulesComposed(m *project.Model, facts []any) []Finding {
	pkgs, composed, hasEntry := composedModules(m, facts)
	if !hasEntry {
		return nil
	}
	var out []Finding
	for _, path := range slices.Sorted(maps.Keys(pkgs)) {
		mf, role := pkgs[path], m.Role(path)
		if role.Area != project.AreaBusiness || role.Layer != project.LayerRoot || !mf.Module.IsValid() || composed[path] {
			continue
		}
		rel := strings.TrimPrefix(strings.TrimPrefix(path, m.Module), "/")
		out = append(out, Finding{Position: mf.Module, Message: Message(rel+".Module is composed by no entry under cmd", Guidance{
			Design:    "The context is declared and left out of every entry, so the process runs without its handlers and use cases",
			Principle: "a bounded context composes itself in its module, and the process runs the contexts its entries compose",
			Change:    "Compose " + rel + ".Module in the entry's fx options before runtime.Lifecycle, as jimu add context does, or delete the context",
		})})
	}
	return out
}

func checkContextModuleShape(pass *analysis.Pass, m *project.Model, role project.Role) {
	files := productionFiles(pass)
	if role.Context == "" || len(files) == 0 {
		return
	}
	if role.Layer != project.LayerRoot {
		checkContextRootExists(pass, m, role, files[0])
		return
	}
	module := "business." + role.Context
	var found []moduleDecl
	for _, f := range files {
		found = append(found, moduleDecls(f, module)...)
	}
	if len(found) == 0 {
		reportAt(pass, files[0].Name.Pos(), "the root package of context "+role.Context+" declares no fx.Module named "+module, Guidance{
			Design:    "The root package has drifted from the generated shape, so the context lacks its single composition point",
			Principle: modulePrinciple,
			Change:    "Declare var Module = fx.Module(\"" + module + "\", ...) in the root package with the context's fx.Provide and fx.Invoke options, as jimu add context generates it",
		})
		return
	}
	first := slices.IndexFunc(found, func(d moduleDecl) bool { return d.name == "Module" })
	if first < 0 {
		reportAt(pass, found[0].call.Pos(), "the root package of context "+role.Context+" holds fx.Module named "+module+" in "+found[0].name, Guidance{
			Design:    "The context exports its module as " + found[0].name + ", so the check that every entry composes the context's Module skips it",
			Principle: modulePrinciple + ", exported as Module",
			Change:    "Rename " + found[0].name + " to Module and compose " + role.Context + ".Module in the entry",
		})
		first = 0
	}
	for i, extra := range found {
		if i == first {
			continue
		}
		reportAt(pass, extra.call.Pos(), "the root package of context "+role.Context+" declares a second fx.Module named "+module, Guidance{
			Design:    "The context composes itself in two places, so the entry can miss or duplicate part of it",
			Principle: modulePrinciple,
			Change:    "Merge the options into the one Module and let the entry list that Module",
		})
	}
}

// moduleDecl is a package variable whose value is an fx.Module call.
type moduleDecl struct {
	name string
	call *ast.CallExpr
}

func moduleDecls(f *ast.File, module string) []moduleDecl {
	var out []moduleDecl
	imports := importNames(f)
	for _, d := range f.Decls {
		gd, ok := d.(*ast.GenDecl)
		if !ok {
			continue
		}
		for _, spec := range gd.Specs {
			vs, ok := spec.(*ast.ValueSpec)
			if !ok || len(vs.Values) != len(vs.Names) {
				continue
			}
			for i, v := range vs.Values {
				call, ok := ast.Unparen(v).(*ast.CallExpr)
				if ok && isPkgCall(imports, call, fxPath, "Module") && len(call.Args) > 0 {
					if name, ok := stringLit(call.Args[0]); ok && name == module {
						out = append(out, moduleDecl{name: vs.Names[i].Name, call: call})
					}
				}
			}
		}
	}
	return out
}

func checkContextRootExists(pass *analysis.Pass, m *project.Model, role project.Role, first *ast.File) {
	dirs := m.Artifacts.BusinessDirs[role.Context]
	rel, err := filepath.Rel(m.Root, filepath.Dir(pass.Fset.Position(first.Package).Filename))
	if len(dirs) == 0 || dirs[0] == project.ContextDir(role.Context) || err != nil || dirs[0] != filepath.ToSlash(rel) {
		return
	}
	reportAt(pass, first.Name.Pos(), "context "+role.Context+" has no root package", Guidance{
		Design:    "The context's root package is missing, so the context lacks its single composition point",
		Principle: modulePrinciple,
		Change:    "Create the root package " + project.ContextDir(role.Context) + " declaring var Module = fx.Module(\"business." + role.Context + "\", ...), as jimu add context generates it",
	})
}

var handlersBoundInModule = Rule{
	ID:        "wiring/handlers-bound-in-module",
	Kind:      KindDesign,
	Checks:    "every handler type the context provides (directly, through `fx.Annotate`/`fx.As`, `fx.Out` structs or `fx.Decorate`), recognised by the registration interface it implements (connect handler, `event.Handler`, message and task handlers; a generated connect client is a client) or, on a concrete type declared in `application` or `transport`, by an exported method a typed `Bind` takes (a context, then one `event.Event`, or a `message.Message` or `task.Task` with its payload), reaches its registration function (`Register*Handler`, `Bind`, `Subscribe`) in the context root package: through a function handed to `fx.Invoke` or to a helper of the service that passes the handler on (including `fx.In` structs and same-package registration helpers), or as a parameter of another package's registration function handed over by name, such as `fx.Invoke(tasks.Bind)`; `fx.Provide` alone leaves it unbound; an outbound Port that takes an event is called by the application and lies outside the check",
	Severity:  SeverityError,
	Mechanism: MechCustom,
	Cost:      CostTypes,
	Scope:     ScopePackage,
	Analyzer:  customRule("wiring/handlers-bound-in-module", "Every provided handler is bound.", checkHandlersBound),
}

var handlerRegistration = regexp.MustCompile(`^(Register\w*|Bind|Subscribe)$`)

func checkHandlersBound(pass *analysis.Pass, m *project.Model, role project.Role) {
	if role.Layer != project.LayerRoot || role.Context == "" || pass.TypesInfo == nil {
		return
	}
	g := buildFxGraph(pass, m, productionFiles(pass))
	for _, p := range g.provided {
		if !g.isBound(p) {
			reportAt(pass, p.arg.Pos(), p.name+" is provided, and no fx.Invoke passes its handler to a registration function", Guidance{
				Design:    "The handler is provided and left unbound, so its route or subscription stays inactive",
				Principle: modulePrinciple + ", binding every handler it provides",
				Change:    "Add an fx.Invoke to the context's Module that passes the handler to its registration call (Register*Handler, Bind or Subscribe), as the generated handlers are bound",
			})
		}
	}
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

func containsType(ts []types.Type, t types.Type) bool {
	for _, c := range ts {
		if types.Identical(c, t) {
			return true
		}
	}
	return false
}

var lastInFxOptions = Rule{
	ID:        "wiring/lifecycle-last",
	Kind:      KindContract,
	GoDoc:     GoDoc{Package: "./internal/pkg/runtime", Symbol: "Lifecycle"},
	Checks:    "the entry's `Lifecycle` module comes after every capability and context module, nested `fx.Options` included",
	Severity:  SeverityError,
	Mechanism: MechCustom,
	Cost:      CostSyntax,
	Scope:     ScopePackage,
	Analyzer:  customRule("wiring/lifecycle-last", "Lifecycle starts after every module binds its handlers.", checkLifecycleLast),
}

func checkLifecycleLast(pass *analysis.Pass, m *project.Model, role project.Role) {
	if role.Area != project.AreaCmd {
		return
	}
	pkgPath := m.Module + "/internal/pkg/runtime"
	files := productionFiles(pass)
	vars := localOptionVars(files)
	for _, f := range files {
		imports := importNames(f)
		ast.Inspect(f, func(n ast.Node) bool {
			call, ok := n.(*ast.CallExpr)
			if !ok || !isPkgCall(imports, call, fxPath, "Options", "New") {
				return true
			}
			var lifecycle ast.Expr
			for _, arg := range flattenOptionArgs(imports, vars, call.Args, map[string]bool{}) {
				isLife, isMod := isLifecycleOrModule(imports, pkgPath, arg)
				switch {
				case isLife:
					lifecycle = arg
				case isMod && lifecycle != nil:
					reportAt(pass, lifecycle.Pos(), "runtime.Lifecycle comes before "+types.ExprString(arg), Guidance{
						Design: "Lifecycle starts the runtimes when its module is reached, so the handlers of modules listed after it are unbound while requests and messages already arrive",
						Change: "Place runtime.Lifecycle after " + types.ExprString(arg),
					})
					return true
				}
			}
			return true
		})
	}
}
