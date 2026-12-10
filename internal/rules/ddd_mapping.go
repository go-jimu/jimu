package rules

import (
	"go/ast"
	"go/types"
	"slices"

	"golang.org/x/tools/go/analysis"

	"github.com/go-jimu/jimu/internal/project"
)

const mappingPrinciple = "a mapping translates values between models, and its callers own I/O"

var pureMapping = Rule{
	ID:        "ddd/pure-mapping",
	Kind:      KindDesign,
	Checks:    "a mapping (a function between a domain type and a DTO or data object: its inputs, receiver included, are only values of one side and its result is the other, plus an optional error) maps values only: Repositories, Transactors and I/O live in its callers; a function from a data object to a query read model has a domain type on neither side and lies outside the rule; application maps aggregates to DTOs, and a mapping that returns an aggregate from an application type obtains it from a factory; test support packages (`*test`) are exempt",
	Severity:  SeverityError,
	Mechanism: MechCustom,
	Cost:      CostTypes,
	Scope:     ScopePackage,
	Analyzer:  customRule("ddd/pure-mapping", "Mappings between models map values only.", checkPureMapping),
}

var ioPackages = map[string]bool{"net": true, "net/http": true, "os": true, "database/sql": true}

// mapping is a function whose inputs (receiver included) are all values of one representation, the domain types of its context or the types its own package declares, and whose results are the other representation plus an optional error.
type mapping struct {
	decl     *ast.FuncDecl
	toDomain types.Type
}

type side int

const (
	sideNone side = iota
	sideDomain
	sideLocal
)

func representation(m *project.Model, t types.Type, context string, pkg *types.Package) side {
	n := namedTypeOf(elemType(t))
	if n == nil || n.Obj().Pkg() == nil || types.IsInterface(n) || isRepositoryType(n) {
		return sideNone
	}
	switch {
	case n.Obj().Pkg() == pkg:
		return sideLocal
	case isDomainType(m, n, context):
		return sideDomain
	}
	return sideNone
}

func mappings(pass *analysis.Pass, m *project.Model, role project.Role) []mapping {
	if role.Area != project.AreaBusiness || role.Context == "" || role.Layer == project.LayerDomain || isTestSupport(pass.Pkg) || pass.TypesInfo == nil {
		return nil
	}
	var out []mapping
	for _, fd := range funcDecls(productionFiles(pass)) {
		fn, ok := pass.TypesInfo.Defs[fd.Name].(*types.Func)
		if !ok {
			continue
		}
		sig := fn.Signature()
		var inputs []*types.Var
		if sig.Recv() != nil {
			inputs = append(inputs, sig.Recv())
		}
		for i := range sig.Params().Len() {
			inputs = append(inputs, sig.Params().At(i))
		}
		from := sideNone
		for i, v := range inputs {
			r := representation(m, v.Type(), role.Context, pass.Pkg)
			if r == sideNone || i > 0 && r != from {
				from = sideNone
				break
			}
			from = r
		}
		if from == sideNone || sig.Results().Len() == 0 {
			continue
		}
		to, ok := mappedResult(m, sig.Results(), from, role.Context, pass.Pkg)
		if !ok {
			continue
		}
		mp := mapping{decl: fd}
		if from == sideLocal && isAggregate(m, elemType(to)) {
			mp.toDomain = elemType(to)
		}
		out = append(out, mp)
	}
	return out
}

func mappedResult(m *project.Model, results *types.Tuple, from side, context string, pkg *types.Package) (types.Type, bool) {
	var to types.Type
	for i := range results.Len() {
		t := results.At(i).Type()
		r := representation(m, t, context, pkg)
		switch {
		case isErrorType(t) && i == results.Len()-1:
		case r != sideNone && r != from && to == nil:
			to = t
		default:
			return nil, false
		}
	}
	return to, to != nil
}

func checkPureMapping(pass *analysis.Pass, m *project.Model, role project.Role) {
	g := Guidance{
		Design:    "The mapping does I/O, so loading sits inside the translation between models",
		Principle: mappingPrinciple,
		Change:    "Let the repository, use case or handler that calls the mapping do the I/O, and pass the mapping its result",
	}
	for _, mp := range mappings(pass, m, role) {
		name := mp.decl.Name.Name
		if role.Layer == project.LayerApplication && mp.toDomain != nil && !callsFactory(pass.TypesInfo, mp.decl, mp.toDomain) {
			reportAt(pass, mp.decl.Name.Pos(), name+" assembles "+typeName(mp.toDomain)+" from an application type", Guidance{
				Design:    "Application rebuilds an aggregate from a DTO, so the aggregate's own factory and stored state are bypassed",
				Principle: mappingPrinciple + "; application maps aggregates to DTOs and takes an aggregate from its repository or a factory",
				Change:    "Load the aggregate through its repository or create it through its factory" + factoryHint(namedTypeOf(mp.toDomain)) + ", and map it to the DTO for the caller",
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

func callsFactory(info *types.Info, decl *ast.FuncDecl, t types.Type) bool {
	n := namedTypeOf(t)
	found := false
	ast.Inspect(decl, func(node ast.Node) bool {
		if call, ok := node.(*ast.CallExpr); ok {
			if fn, ok := calleeOf(info, call).(*types.Func); ok && isFactoryOf(fn, n) {
				found = true
			}
		}
		return !found
	})
	return found
}

func isStatefulDependency(m *project.Model, t types.Type) bool {
	adopted := m.Recognises(project.ComponentsModule) && (isNamedSymbol(t, "transaction.Transactor") || isNamedSymbol(t, "transaction.Manager"))
	return isRepositoryType(t) || adopted || isNamedSymbol(t, "jimuxorm.DB") || isNamedSymbol(t, "jimumysql.DB") || isNamedSymbol(t, "jimupgx.DB")
}

// doesIO reports whether fn takes a context, or is a function or method of an I/O package that returns an error or takes one of the package's pointer or interface types, such as a connection or a ResponseWriter.
func doesIO(fn *types.Func) bool {
	sig := fn.Signature()
	for v := range sig.Params().Variables() {
		if isContext(v.Type()) {
			return true
		}
	}
	if fn.Pkg() == nil || !ioPackages[fn.Pkg().Path()] {
		return false
	}
	if res := sig.Results(); res.Len() > 0 && isErrorType(res.At(res.Len()-1).Type()) {
		return true
	}
	vars := slices.Collect(sig.Params().Variables())
	if sig.Recv() != nil {
		vars = append(vars, sig.Recv())
	}
	for _, v := range vars {
		if ioHandle(v.Type()) {
			return true
		}
	}
	return false
}

func ioHandle(t types.Type) bool {
	if p, ok := types.Unalias(t).(*types.Pointer); ok {
		t = p.Elem()
	} else if !types.IsInterface(t) {
		return false
	}
	n := namedTypeOf(t)
	return n != nil && n.Obj().Pkg() != nil && ioPackages[n.Obj().Pkg().Path()]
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

func isDomainType(m *project.Model, t types.Type, context string) bool {
	n := namedTypeOf(elemType(t))
	if n == nil || n.Obj().Pkg() == nil || types.IsInterface(n) {
		return false
	}
	r := m.Role(n.Obj().Pkg().Path())
	return r.Layer == project.LayerDomain && r.Context == context
}

var convertCopyMutableFields = Rule{
	ID:        "ddd/convert-copy-mutable-fields",
	Kind:      KindDesign,
	Checks:    "a mapping between a domain type and a data object (as `ddd/pure-mapping` defines it) copies the `[]byte`, slices and maps it reads from its input into its result; a value the mapping builds or decodes, and one it places in a value it encodes, share nothing",
	Severity:  SeverityWarning,
	Mechanism: MechCustom,
	Cost:      CostTypes,
	Scope:     ScopePackage,
	Analyzer:  customRule("ddd/convert-copy-mutable-fields", "Mappings between models copy shared storage.", checkConvertCopies),
}

// inputStorage reports whether an expression of decl reads storage its inputs hold: a parameter or the receiver, a variable assigned or ranged from one, and what a selector, index, slice or dereference of them reaches.
func inputStorage(pass *analysis.Pass, decl *ast.FuncDecl) func(ast.Expr) bool {
	inputs := map[types.Object]bool{}
	fields := append([]*ast.Field(nil), decl.Type.Params.List...)
	if decl.Recv != nil {
		fields = append(fields, decl.Recv.List...)
	}
	for _, f := range fields {
		for _, name := range f.Names {
			inputs[pass.TypesInfo.Defs[name]] = true
		}
	}
	var reads func(ast.Expr) bool
	reads = func(e ast.Expr) bool {
		switch e := ast.Unparen(e).(type) {
		case *ast.Ident:
			return inputs[pass.TypesInfo.ObjectOf(e)]
		case *ast.SelectorExpr:
			return reads(e.X)
		case *ast.IndexExpr:
			return reads(e.X)
		case *ast.SliceExpr:
			return reads(e.X)
		case *ast.StarExpr:
			return reads(e.X)
		}
		return false
	}
	derive := func(lhs ast.Expr) {
		if id, ok := lhs.(*ast.Ident); ok && id.Name != "_" {
			inputs[pass.TypesInfo.ObjectOf(id)] = true
		}
	}
	ast.Inspect(decl, func(n ast.Node) bool {
		switch n := n.(type) {
		case *ast.RangeStmt:
			if reads(n.X) && n.Value != nil {
				derive(n.Value)
			}
		case *ast.AssignStmt:
			for i, rhs := range n.Rhs {
				if i < len(n.Lhs) && len(n.Lhs) == len(n.Rhs) && reads(rhs) {
					derive(n.Lhs[i])
				}
			}
		}
		return true
	})
	return reads
}

func checkConvertCopies(pass *analysis.Pass, m *project.Model, role project.Role) {
	if role.Layer != project.LayerInfrastructure {
		return
	}
	for _, mp := range mappings(pass, m, role) {
		name := mp.decl.Name.Name
		shared := inputStorage(pass, mp.decl)
		check := func(value ast.Expr) {
			switch ast.Unparen(value).(type) {
			case *ast.SelectorExpr, *ast.Ident:
			default:
				return
			}
			if !shared(value) {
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
		kept := resultTypes(pass, mp.decl)
		ast.Inspect(mp.decl, func(n ast.Node) bool {
			switch n := n.(type) {
			case *ast.CompositeLit:
				if !kept[namedTypeOf(pass.TypesInfo.TypeOf(n))] {
					return true
				}
				for _, elt := range n.Elts {
					if kv, ok := elt.(*ast.KeyValueExpr); ok {
						if id, ok := kv.Value.(*ast.Ident); !ok || id.Name != "nil" {
							check(kv.Value)
						}
					}
				}
			case *ast.AssignStmt:
				for i, rhs := range n.Rhs {
					if i < len(n.Lhs) {
						if sel, ok := n.Lhs[i].(*ast.SelectorExpr); ok && kept[namedTypeOf(pass.TypesInfo.TypeOf(sel.X))] {
							check(rhs)
						}
					}
				}
			}
			return true
		})
	}
}

// resultTypes returns the named types the result of the mapping decl holds: the result type and the types its fields reach.
func resultTypes(pass *analysis.Pass, decl *ast.FuncDecl) map[*types.Named]bool {
	out := map[*types.Named]bool{}
	var reach func(types.Type)
	reach = func(t types.Type) {
		switch t := types.Unalias(t).(type) {
		case *types.Pointer:
			reach(t.Elem())
		case *types.Slice:
			reach(t.Elem())
		case *types.Array:
			reach(t.Elem())
		case *types.Map:
			reach(t.Elem())
		case *types.Struct:
			for f := range t.Fields() {
				reach(f.Type())
			}
		case *types.Named:
			if !out[t] {
				out[t] = true
				reach(t.Underlying())
			}
		}
	}
	if decl.Type.Results != nil {
		for _, field := range decl.Type.Results.List {
			reach(pass.TypesInfo.TypeOf(field.Type))
		}
	}
	return out
}
