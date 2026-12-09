package rules

import (
	"fmt"
	"go/ast"
	"go/token"
	"go/types"
	"strings"

	"golang.org/x/tools/go/analysis"

	"github.com/go-jimu/jimu/internal/project"
)

const invariantPrinciple = "a domain type with invariants guards them in its factory and methods"

func invariantType(m *project.Model, t types.Type) (*types.Named, bool) {
	n := namedTypeOf(t)
	if n == nil || n.Obj().Pkg() == nil || m.Role(n.Obj().Pkg().Path()).Layer != project.LayerDomain {
		return nil, false
	}
	if _, isIface := n.Underlying().(*types.Interface); isIface {
		return nil, false
	}
	return n, hasFactory(n) || hasValidate(n)
}

func hasFactory(n *types.Named) bool {
	return len(factories(n)) > 0
}

func factories(n *types.Named) []string {
	scope := n.Obj().Pkg().Scope()
	var out []string
	for _, name := range scope.Names() {
		if fn, ok := scope.Lookup(name).(*types.Func); ok && isFactoryOf(fn, n) {
			out = append(out, name)
		}
	}
	return out
}

// isFactoryOf reports whether fn is an exported function of n's package returning n or a pointer to it, optionally with an error, whose parameters are all of other types.
func isFactoryOf(fn *types.Func, n *types.Named) bool {
	sig := fn.Signature()
	if !fn.Exported() || fn.Pkg() != n.Obj().Pkg() || sig.Recv() != nil {
		return false
	}
	results := sig.Results()
	switch {
	case results.Len() == 2 && isErrorType(results.At(1).Type()):
	case results.Len() != 1:
		return false
	}
	if namedTypeOf(results.At(0).Type()) != n {
		return false
	}
	for p := range sig.Params().Variables() {
		if namedTypeOf(p.Type()) == n {
			return false
		}
	}
	return true
}

func hasValidate(n *types.Named) bool {
	obj, _, _ := types.LookupFieldOrMethod(types.NewPointer(n), true, n.Obj().Pkg(), "Validate")
	fn, ok := obj.(*types.Func)
	return ok && fn.Signature().Params().Len() == 0 && fn.Signature().Results().Len() == 1
}

var changeThroughMethods = Rule{
	ID:        "ddd/change-through-methods",
	Kind:      KindDesign,
	Checks:    "outside domain and infrastructure, domain types with invariants (a type with a factory, an exported function of its domain package returning it or a pointer to it, optionally with an error, whose parameters are all of other types, such as `NewOrder` or `ParseEmail`, or with a `Validate()` method) change through their methods: assignment, index assignment and address-of on their fields stay in domain; test support packages (`*test`) are exempt",
	Severity:  SeverityError,
	Mechanism: MechCustom,
	Cost:      CostTypes,
	Scope:     ScopePackage,
	Analyzer:  customRule("ddd/change-through-methods", "Domain types with invariants change through their methods.", checkChangeThroughMethods),
}

func checkChangeThroughMethods(pass *analysis.Pass, m *project.Model, role project.Role) {
	if role.Area != project.AreaBusiness || isTestSupport(pass.Pkg) || role.Layer == project.LayerDomain || role.Layer == project.LayerInfrastructure || pass.TypesInfo == nil {
		return
	}
	report := func(expr ast.Expr, verb string) {
		owner, field, ok := invariantField(pass.TypesInfo, m, expr)
		if !ok {
			return
		}
		reportAt(pass, expr.Pos(), verb+" "+typeName(owner)+"."+field+" outside domain", Guidance{
			Design:    "The caller decides a change the domain type owns, so a domain method is missing",
			Principle: invariantPrinciple,
			Change:    "Name the business operation as a method on " + typeName(owner) + " in domain, and call it here",
		})
	}
	for _, f := range productionFiles(pass) {
		ast.Inspect(f, func(n ast.Node) bool {
			switch n := n.(type) {
			case *ast.AssignStmt:
				for _, lhs := range n.Lhs {
					report(lhs, "assigns")
				}
			case *ast.IncDecStmt:
				report(n.X, "assigns")
			case *ast.UnaryExpr:
				if n.Op.String() == "&" {
					report(n.X, "takes the address of")
				}
			}
			return true
		})
	}
}

func invariantField(info *types.Info, m *project.Model, expr ast.Expr) (types.Type, string, bool) {
	for {
		switch e := ast.Unparen(expr).(type) {
		case *ast.IndexExpr:
			expr = e.X
		case *ast.StarExpr:
			expr = e.X
		case *ast.SelectorExpr:
			if sel := info.Selections[e]; sel != nil && sel.Kind() == types.FieldVal {
				if _, ok := invariantType(m, sel.Recv()); ok {
					return sel.Recv(), e.Sel.Name, true
				}
			}
			expr = e.X
		default:
			return nil, "", false
		}
	}
}

var createThroughFactory = Rule{
	ID:        "ddd/create-through-factory",
	Kind:      KindDesign,
	Checks:    "application and transport create domain types with invariants (as `ddd/change-through-methods` defines them) through a factory, zero values included; struct literals (`T{}` included), conversions such as `domain.Email(s)` and `new(T)` belong to domain and infrastructure, which restores persisted state with literals; `T{}` returned beside an error other than `nil` and `T{}` that a value is compared with are placeholders any layer writes; `var x T` declares a variable a factory assigns later; test support packages (`*test`) are exempt",
	Severity:  SeverityError,
	Mechanism: MechCustom,
	Cost:      CostTypes,
	Scope:     ScopePackage,
	Analyzer:  customRule("ddd/create-through-factory", "Domain types with invariants come from their factories.", checkCreateThroughFactory),
}

const built = "%s is built outside domain without its factory"

// created is a domain value an expression or declaration brings into being without a factory.
type created struct {
	pos   token.Pos
	typ   types.Type
	found string
	zero  bool
}

func checkCreateThroughFactory(pass *analysis.Pass, m *project.Model, role project.Role) {
	if role.Area != project.AreaBusiness || isTestSupport(pass.Pkg) || pass.TypesInfo == nil {
		return
	}
	if role.Layer != project.LayerApplication && role.Layer != project.LayerTransport {
		return
	}
	for _, f := range productionFiles(pass) {
		unused := unusedZeros(pass.TypesInfo, f)
		ast.Inspect(f, func(n ast.Node) bool {
			if lit, ok := n.(*ast.CompositeLit); ok && unused[lit] {
				return true
			}
			for _, c := range createdValues(pass.TypesInfo, n) {
				named, invariants := invariantType(m, c.typ)
				if !invariants {
					continue
				}
				name := typeName(named)
				change := "Create " + name + " through its domain factory" + factoryHint(named) + ", and pass the factory a plain parameter type when it needs many inputs"
				if c.zero {
					change = "Create " + name + " through its domain factory" + factoryHint(named) + " where its inputs are known; a variable the factory assigns later is declared as var x " + name
				}
				reportAt(pass, c.pos, fmt.Sprintf(c.found, name), Guidance{
					Design:    "The caller assembles the domain value itself, so the factory that enforces its invariants is bypassed",
					Principle: invariantPrinciple,
					Change:    change,
				})
			}
			return true
		})
	}
}

// unusedZeros returns the empty literals of f that create no value a caller uses: one returned beside an error that is not nil, and one a value is compared with.
func unusedZeros(info *types.Info, f *ast.File) map[*ast.CompositeLit]bool {
	out := map[*ast.CompositeLit]bool{}
	mark := func(e ast.Expr) {
		if lit, ok := ast.Unparen(e).(*ast.CompositeLit); ok && len(lit.Elts) == 0 {
			out[lit] = true
		}
	}
	ast.Inspect(f, func(n ast.Node) bool {
		switch n := n.(type) {
		case *ast.ReturnStmt:
			if len(n.Results) < 2 {
				return true
			}
			last := n.Results[len(n.Results)-1]
			if t := info.TypeOf(last); t == nil || !isErrorType(t) || info.Types[last].IsNil() {
				return true
			}
			for _, r := range n.Results[:len(n.Results)-1] {
				mark(r)
			}
		case *ast.BinaryExpr:
			if n.Op == token.EQL || n.Op == token.NEQ {
				mark(n.X)
				mark(n.Y)
			}
		}
		return true
	})
	return out
}

func createdValues(info *types.Info, n ast.Node) []created {
	switch n := n.(type) {
	case *ast.CompositeLit:
		return []created{{pos: n.Pos(), typ: info.TypeOf(n), found: built}}
	case *ast.CallExpr:
		if tv, ok := info.Types[n.Fun]; ok && tv.IsType() && len(n.Args) == 1 {
			return []created{{pos: n.Pos(), typ: tv.Type, found: built}}
		}
		if isBuiltin(info, n.Fun, "new") && len(n.Args) == 1 {
			if tv, ok := info.Types[n.Args[0]]; ok && tv.IsType() {
				return []created{{pos: n.Pos(), typ: tv.Type, found: "new(%[1]s) creates a zero %[1]s outside domain without its factory", zero: true}}
			}
		}
	}
	return nil
}

func isBuiltin(info *types.Info, fun ast.Expr, name string) bool {
	id, ok := ast.Unparen(fun).(*ast.Ident)
	if !ok {
		return false
	}
	b, ok := info.Uses[id].(*types.Builtin)
	return ok && b.Name() == name
}

func factoryHint(n *types.Named) string {
	names := factories(n)
	switch len(names) {
	case 0:
		return ""
	case 1:
		return " (" + names[0] + ")"
	}
	return " (" + strings.Join(names[:len(names)-1], ", ") + " or " + names[len(names)-1] + ")"
}

func isTestSupport(pkg *types.Package) bool {
	return strings.HasSuffix(pkg.Name(), "test") && !strings.HasSuffix(pkg.Name(), "_test")
}
