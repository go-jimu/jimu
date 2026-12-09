package rules

import (
	"go/ast"
	"go/types"

	"golang.org/x/tools/go/analysis"

	"github.com/go-jimu/jimu/internal/project"
)

func isAggregate(m *project.Model, t types.Type) bool {
	n := namedTypeOf(t)
	if n == nil || n.Obj().Pkg() == nil || m.Role(n.Obj().Pkg().Path()).Layer != project.LayerDomain {
		return false
	}
	st, ok := n.Underlying().(*types.Struct)
	if !ok {
		return false
	}
	for i := range st.NumFields() {
		ft := st.Field(i).Type()
		if isNamedSymbol(ft, "event.Events") || isNamedSymbol(ft, "event.Collection") {
			return true
		}
	}
	return false
}

func typeName(t types.Type) string {
	if n := namedTypeOf(t); n != nil && n.Obj().Pkg() != nil {
		return n.Obj().Pkg().Name() + "." + n.Obj().Name()
	}
	return types.TypeString(t, nil)
}

const aggregatePrinciple = "an aggregate guards its invariants and records its events"

var aggregateMutateViaMethods = Rule{
	ID:        "ddd/aggregate-mutate-via-methods",
	Checks:    "outside domain, aggregates (domain structs holding `event.Events`) change through their methods: assignment, index assignment and address-of on their fields stay in domain",
	Severity:  SeverityError,
	Stage:     StageExperimental,
	Mechanism: MechCustom,
	Cost:      CostTypes,
	Scope:     ScopePackage,
	Analyzer:  customRule("ddd/aggregate-mutate-via-methods", "Aggregates change through their methods.", checkAggregateMutation),
}

func checkAggregateMutation(pass *analysis.Pass, m *project.Model, role project.Role) {
	if role.Layer == project.LayerDomain || pass.TypesInfo == nil {
		return
	}
	report := func(expr ast.Expr, verb string) {
		owner, field, ok := aggregateField(pass.TypesInfo, m, expr)
		if !ok {
			return
		}
		reportAt(pass, expr.Pos(), verb+" "+typeName(owner)+"."+field+" outside domain", Guidance{
			Design:    "The caller decides a change the aggregate owns, so a domain method is missing",
			Principle: aggregatePrinciple,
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

func aggregateField(info *types.Info, m *project.Model, expr ast.Expr) (types.Type, string, bool) {
	for {
		switch e := ast.Unparen(expr).(type) {
		case *ast.IndexExpr:
			expr = e.X
		case *ast.StarExpr:
			expr = e.X
		case *ast.SelectorExpr:
			if sel := info.Selections[e]; sel != nil && sel.Kind() == types.FieldVal && isAggregate(m, sel.Recv()) {
				return sel.Recv(), e.Sel.Name, true
			}
			expr = e.X
		default:
			return nil, "", false
		}
	}
}

var noLiteralAggregateNew = Rule{
	ID:        "ddd/no-literal-aggregate-new",
	Checks:    "aggregate struct literals live in domain, `infrastructure/convert.go` and `application/assembler.go`; restored values call `Validate()`; new ones use domain factories",
	Severity:  SeverityError,
	Stage:     StageExperimental,
	Mechanism: MechCustom,
	Cost:      CostTypes,
	Scope:     ScopePackage,
	Analyzer:  customRule("ddd/no-literal-aggregate-new", "Aggregates come from factories or validated restores.", checkAggregateLiterals),
}

func checkAggregateLiterals(pass *analysis.Pass, m *project.Model, role project.Role) {
	if role.Layer == project.LayerDomain || pass.TypesInfo == nil {
		return
	}
	for _, f := range productionFiles(pass) {
		restore := isRestoreFile(role, fileName(pass, f))
		for _, d := range f.Decls {
			validates := callsValidate(pass.TypesInfo, m, d)
			ast.Inspect(d, func(n ast.Node) bool {
				lit, ok := n.(*ast.CompositeLit)
				if !ok || !isAggregate(m, pass.TypesInfo.TypeOf(lit)) {
					return true
				}
				name := typeName(pass.TypesInfo.TypeOf(lit))
				switch {
				case !restore:
					reportAt(pass, lit.Pos(), name+" is built as a literal outside domain", Guidance{
						Design:    "The caller assembles the aggregate itself, so the factory that enforces its invariants is bypassed",
						Principle: aggregatePrinciple + "; it comes into being through its domain factory",
						Change:    "Create " + name + " through its domain factory, and restore stored ones in infrastructure/convert.go",
					})
				case !validates:
					reportAt(pass, lit.Pos(), fileName(pass, f)+" restores "+name+" without calling Validate()", Guidance{
						Design:    "The restored aggregate enters the model unchecked, so stored state that breaks an invariant goes unnoticed",
						Principle: aggregatePrinciple + " on every path into the model",
						Change:    "Call Validate() on the restored " + name + " in convert.go and return its error",
					})
				}
				return true
			})
		}
	}
}

func isRestoreFile(role project.Role, file string) bool {
	return (role.Layer == project.LayerInfrastructure && role.Sub == "" && file == "convert.go") ||
		(role.Layer == project.LayerApplication && role.Sub == "" && file == "assembler.go")
}

func callsValidate(info *types.Info, m *project.Model, node ast.Node) bool {
	found := false
	ast.Inspect(node, func(n ast.Node) bool {
		call, ok := n.(*ast.CallExpr)
		if !ok {
			return !found
		}
		if fn, ok := calleeOf(info, call).(*types.Func); ok && fn.Name() == "Validate" && isAggregate(m, recvType(fn)) {
			found = true
		}
		return !found
	})
	return found
}

var pureMapping = Rule{
	ID:        "ddd/pure-mapping",
	Checks:    "`convert.go` and `assembler.go` map values only: Repositories, Transactors and I/O live in the callers",
	Severity:  SeverityError,
	Stage:     StageExperimental,
	Mechanism: MechCustom,
	Cost:      CostTypes,
	Scope:     ScopePackage,
	Analyzer:  customRule("ddd/pure-mapping", "Mapping files map values only.", checkPureMapping),
}

var ioPackages = map[string]bool{"net": true, "net/http": true, "os": true, "database/sql": true}

func checkPureMapping(pass *analysis.Pass, _ *project.Model, role project.Role) {
	if role.Area != project.AreaBusiness || pass.TypesInfo == nil {
		return
	}
	g := Guidance{
		Design:    "The mapping does I/O, so loading sits inside the translation between models",
		Principle: "convert.go and assembler.go translate between models, and their callers own I/O",
		Change:    "Let the repository, use case or handler that calls the mapping do the I/O, and pass the mapping its result",
	}
	for _, f := range productionFiles(pass) {
		file := fileName(pass, f)
		if file != "convert.go" && file != "assembler.go" {
			continue
		}
		ast.Inspect(f, func(n ast.Node) bool {
			switch n := n.(type) {
			case *ast.Ident:
				if v, ok := pass.TypesInfo.Defs[n].(*types.Var); ok && isStatefulDependency(v.Type()) {
					reportAt(pass, n.Pos(), file+" holds "+typeName(v.Type()), g)
				}
			case *ast.CallExpr:
				if fn, ok := calleeOf(pass.TypesInfo, n).(*types.Func); ok && doesIO(fn) {
					reportAt(pass, n.Pos(), file+" calls "+callName(fn), g)
				}
			}
			return true
		})
	}
}

func isStatefulDependency(t types.Type) bool {
	return isRepositoryType(t) || isNamedSymbol(t, "transaction.Transactor") || isNamedSymbol(t, "transaction.Manager") || isNamedSymbol(t, "jimuxorm.DB")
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

var convertCopyMutableFields = Rule{
	ID:        "ddd/convert-copy-mutable-fields",
	Checks:    "`convert.go` copies `[]byte`, slices and maps",
	Severity:  SeverityWarning,
	Stage:     StageExperimental,
	Mechanism: MechCustom,
	Cost:      CostTypes,
	Scope:     ScopePackage,
	Analyzer:  customRule("ddd/convert-copy-mutable-fields", "Conversions copy shared storage.", checkConvertCopies),
}

func checkConvertCopies(pass *analysis.Pass, _ *project.Model, role project.Role) {
	if role.Layer != project.LayerInfrastructure || pass.TypesInfo == nil {
		return
	}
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
			reportAt(pass, value.Pos(), "convert.go shares "+types.ExprString(value)+" ("+types.TypeString(t, types.RelativeTo(pass.Pkg))+") with its copy", Guidance{
				Design:    "The domain model and the data object share one backing store, so a change on one side leaks into the other",
				Principle: "each model owns its state, and convert.go translates by value",
				Change:    "Copy the value with slices.Clone, maps.Clone or bytes.Clone",
			})
		}
	}
	for _, f := range productionFiles(pass) {
		if fileName(pass, f) != "convert.go" {
			continue
		}
		ast.Inspect(f, func(n ast.Node) bool {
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
