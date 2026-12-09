package rules

import (
	"go/ast"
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
	fn, ok := n.Obj().Pkg().Scope().Lookup("New" + n.Obj().Name()).(*types.Func)
	if !ok {
		return false
	}
	results := fn.Signature().Results()
	return results.Len() > 0 && namedTypeOf(results.At(0).Type()) == n
}

func hasValidate(n *types.Named) bool {
	obj, _, _ := types.LookupFieldOrMethod(types.NewPointer(n), true, n.Obj().Pkg(), "Validate")
	fn, ok := obj.(*types.Func)
	return ok && fn.Signature().Params().Len() == 0 && fn.Signature().Results().Len() == 1
}

var changeThroughMethods = Rule{
	ID:        "ddd/change-through-methods",
	Kind:      KindDesign,
	Checks:    "outside domain and infrastructure, domain types with invariants (a `NewXxx` factory or a `Validate()` method) change through their methods: assignment, index assignment and address-of on their fields stay in domain; test support packages (`*test`) are exempt",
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
	Checks:    "application and transport create domain types with invariants through their factory, leaving struct literals and conversions such as `domain.Email(s)` to domain; infrastructure restores persisted state with literals and returns the value after `Validate()` passes; test support packages (`*test`) are exempt",
	Severity:  SeverityError,
	Mechanism: MechCustom,
	Cost:      CostTypes,
	Scope:     ScopePackage,
	Analyzer:  customRule("ddd/create-through-factory", "Domain types with invariants come from factories or validated restores.", checkCreateThroughFactory),
}

func checkCreateThroughFactory(pass *analysis.Pass, m *project.Model, role project.Role) {
	if role.Area != project.AreaBusiness || isTestSupport(pass.Pkg) || pass.TypesInfo == nil {
		return
	}
	switch role.Layer {
	case project.LayerApplication, project.LayerTransport, project.LayerInfrastructure:
	default:
		return
	}
	for _, f := range productionFiles(pass) {
		for _, d := range f.Decls {
			validates := callsValidate(pass.TypesInfo, m, d)
			ast.Inspect(d, func(n ast.Node) bool {
				pos, t, ok := createdValue(pass.TypesInfo, n)
				if !ok {
					return true
				}
				named, invariants := invariantType(m, t)
				if !invariants {
					return true
				}
				name := typeName(named)
				switch {
				case role.Layer != project.LayerInfrastructure:
					reportAt(pass, pos.Pos(), name+" is built outside domain without its factory", Guidance{
						Design:    "The caller assembles the domain value itself, so the factory that enforces its invariants is bypassed",
						Principle: invariantPrinciple,
						Change:    "Create " + name + " through its domain factory" + factoryHint(named) + ", and pass the factory a plain parameter type when it needs many inputs",
					})
				case !validates:
					reportAt(pass, pos.Pos(), enclosingName(d)+" restores "+name+" without calling Validate()", Guidance{
						Design:    "The restored value enters the model unchecked, so stored state that breaks an invariant goes unnoticed",
						Principle: invariantPrinciple + " on every path into the model",
						Change:    "Call Validate() on the restored " + name + " before returning it, and return its error",
					})
				}
				return true
			})
		}
	}
}

func createdValue(info *types.Info, n ast.Node) (ast.Node, types.Type, bool) {
	switch n := n.(type) {
	case *ast.CompositeLit:
		return n, info.TypeOf(n), true
	case *ast.CallExpr:
		if tv, ok := info.Types[n.Fun]; ok && tv.IsType() && len(n.Args) == 1 {
			return n, tv.Type, true
		}
	}
	return nil, nil, false
}

func factoryHint(n *types.Named) string {
	if hasFactory(n) {
		return " (New" + n.Obj().Name() + ")"
	}
	return ""
}

func enclosingName(d ast.Decl) string {
	if fd, ok := d.(*ast.FuncDecl); ok {
		return fd.Name.Name
	}
	return "the declaration"
}

func callsValidate(info *types.Info, m *project.Model, node ast.Node) bool {
	found := false
	ast.Inspect(node, func(n ast.Node) bool {
		call, ok := n.(*ast.CallExpr)
		if !ok {
			return !found
		}
		if fn, ok := calleeOf(info, call).(*types.Func); ok && fn.Name() == "Validate" {
			if _, ok := invariantType(m, recvType(fn)); ok {
				found = true
			}
		}
		return !found
	})
	return found
}

func isTestSupport(pkg *types.Package) bool {
	return strings.HasSuffix(pkg.Name(), "test") && !strings.HasSuffix(pkg.Name(), "_test")
}
