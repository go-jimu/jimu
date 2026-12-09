package rules

import (
	"go/ast"
	"go/types"

	"golang.org/x/tools/go/analysis"

	"github.com/go-jimu/jimu/internal/project"
)

const mappingPrinciple = "a mapping translates values between models, and its callers own I/O"

var pureMapping = Rule{
	ID:        "ddd/pure-mapping",
	Kind:      KindDesign,
	Checks:    "functions mapping between a domain type and a DTO or data object map values only: Repositories, Transactors and I/O live in the callers; application maps entities to DTOs in that direction only",
	Severity:  SeverityError,
	Mechanism: MechCustom,
	Cost:      CostTypes,
	Scope:     ScopePackage,
	Analyzer:  customRule("ddd/pure-mapping", "Mappings between models map values only.", checkPureMapping),
}

var ioPackages = map[string]bool{"net": true, "net/http": true, "os": true, "database/sql": true}

// mapping is a function whose signature joins a concrete domain type of its context with a concrete type its own package declares; ports and repositories are interfaces, so constructors taking them are no mappings.
type mapping struct {
	decl     *ast.FuncDecl
	toDomain types.Type
}

func mappings(pass *analysis.Pass, m *project.Model, role project.Role) []mapping {
	if role.Area != project.AreaBusiness || role.Context == "" || role.Layer == project.LayerDomain || pass.TypesInfo == nil {
		return nil
	}
	var out []mapping
	for _, fd := range funcDecls(productionFiles(pass)) {
		fn, ok := pass.TypesInfo.Defs[fd.Name].(*types.Func)
		if !ok {
			continue
		}
		sig := fn.Signature()
		var inputs, outputs []types.Type
		if sig.Recv() != nil {
			inputs = append(inputs, sig.Recv().Type())
		}
		for i := range sig.Params().Len() {
			if isContext(sig.Params().At(i).Type()) {
				inputs = nil
				break
			}
			inputs = append(inputs, sig.Params().At(i).Type())
		}
		if len(inputs) == 0 {
			continue
		}
		for i := range sig.Results().Len() {
			outputs = append(outputs, sig.Results().At(i).Type())
		}
		all := append(append([]types.Type(nil), inputs...), outputs...)
		if !anyType(all, func(t types.Type) bool { return isDomainType(m, t, role.Context) }) ||
			!anyType(all, func(t types.Type) bool { return isLocalType(t, pass.Pkg) }) {
			continue
		}
		mp := mapping{decl: fd}
		if anyType(inputs, func(t types.Type) bool { return isLocalType(t, pass.Pkg) }) {
			for _, t := range outputs {
				if _, ok := invariantType(m, elemType(t)); ok {
					mp.toDomain = elemType(t)
				}
			}
		}
		out = append(out, mp)
	}
	return out
}

func checkPureMapping(pass *analysis.Pass, m *project.Model, role project.Role) {
	g := Guidance{
		Design:    "The mapping does I/O, so loading sits inside the translation between models",
		Principle: mappingPrinciple,
		Change:    "Let the repository, use case or handler that calls the mapping do the I/O, and pass the mapping its result",
	}
	for _, mp := range mappings(pass, m, role) {
		name := mp.decl.Name.Name
		if role.Layer == project.LayerApplication && mp.toDomain != nil {
			reportAt(pass, mp.decl.Name.Pos(), name+" assembles "+typeName(mp.toDomain)+" from an application type", Guidance{
				Design:    "Application rebuilds an entity from a DTO, so the entity's own factory and stored state are bypassed",
				Principle: mappingPrinciple + "; application maps entities to DTOs in that direction only",
				Change:    "Load the entity through its repository or create it through its factory, and map it to the DTO for the caller",
			})
		}
		ast.Inspect(mp.decl, func(n ast.Node) bool {
			switch n := n.(type) {
			case *ast.Ident:
				if v, ok := pass.TypesInfo.Defs[n].(*types.Var); ok && isStatefulDependency(m, v.Type()) {
					reportAt(pass, n.Pos(), name+" holds "+typeName(v.Type()), g)
				}
			case *ast.CallExpr:
				if fn, ok := calleeOf(pass.TypesInfo, n).(*types.Func); ok && doesIO(fn) {
					reportAt(pass, n.Pos(), name+" calls "+callName(fn), g)
				}
			}
			return true
		})
	}
}

func isStatefulDependency(m *project.Model, t types.Type) bool {
	adopted := m.Recognises(project.ComponentsModule) && (isNamedSymbol(t, "transaction.Transactor") || isNamedSymbol(t, "transaction.Manager"))
	return isRepositoryType(t) || adopted || isNamedSymbol(t, "jimuxorm.DB")
}

func doesIO(fn *types.Func) bool {
	if fn.Pkg() != nil && ioPackages[fn.Pkg().Path()] {
		return true
	}
	params := fn.Signature().Params()
	for i := range params.Len() {
		if isContext(params.At(i).Type()) {
			return true
		}
	}
	return false
}

func elemType(t types.Type) types.Type {
	for {
		switch u := types.Unalias(t).(type) {
		case *types.Pointer:
			t = u.Elem()
		case *types.Slice:
			t = u.Elem()
		default:
			return t
		}
	}
}

func anyType(ts []types.Type, pred func(types.Type) bool) bool {
	for _, t := range ts {
		if pred(t) {
			return true
		}
	}
	return false
}

func isDomainType(m *project.Model, t types.Type, context string) bool {
	n := namedTypeOf(elemType(t))
	if n == nil || n.Obj().Pkg() == nil || types.IsInterface(n) {
		return false
	}
	r := m.Role(n.Obj().Pkg().Path())
	return r.Layer == project.LayerDomain && r.Context == context
}

func isLocalType(t types.Type, pkg *types.Package) bool {
	n := namedTypeOf(elemType(t))
	return n != nil && n.Obj().Pkg() == pkg && !types.IsInterface(n)
}

var convertCopyMutableFields = Rule{
	ID:        "ddd/convert-copy-mutable-fields",
	Kind:      KindDesign,
	Checks:    "functions mapping between a domain type and a data object copy `[]byte`, slices and maps",
	Severity:  SeverityWarning,
	Mechanism: MechCustom,
	Cost:      CostTypes,
	Scope:     ScopePackage,
	Analyzer:  customRule("ddd/convert-copy-mutable-fields", "Mappings between models copy shared storage.", checkConvertCopies),
}

func checkConvertCopies(pass *analysis.Pass, m *project.Model, role project.Role) {
	if role.Layer != project.LayerInfrastructure {
		return
	}
	for _, mp := range mappings(pass, m, role) {
		name := mp.decl.Name.Name
		check := func(value ast.Expr) {
			switch ast.Unparen(value).(type) {
			case *ast.SelectorExpr, *ast.Ident:
			default:
				return
			}
			t := pass.TypesInfo.TypeOf(value)
			if t == nil {
				return
			}
			switch t.Underlying().(type) {
			case *types.Slice, *types.Map:
				reportAt(pass, value.Pos(), name+" shares "+types.ExprString(value)+" ("+types.TypeString(t, types.RelativeTo(pass.Pkg))+") with its copy", Guidance{
					Design:    "The domain model and the data object share one backing store, so a change on one side leaks into the other",
					Principle: "each model owns its state, and a mapping translates by value",
					Change:    "Copy the value with slices.Clone, maps.Clone or bytes.Clone",
				})
			}
		}
		ast.Inspect(mp.decl, func(n ast.Node) bool {
			switch n := n.(type) {
			case *ast.KeyValueExpr:
				if id, ok := n.Value.(*ast.Ident); !ok || id.Name != "nil" {
					check(n.Value)
				}
			case *ast.AssignStmt:
				for i, rhs := range n.Rhs {
					if i < len(n.Lhs) {
						if _, ok := n.Lhs[i].(*ast.SelectorExpr); ok {
							check(rhs)
						}
					}
				}
			}
			return true
		})
	}
}
