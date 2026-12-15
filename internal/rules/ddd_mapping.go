package rules

import (
	"go/ast"
	"go/token"
	"go/types"
	"slices"

	"golang.org/x/tools/go/analysis"
	"golang.org/x/tools/go/ssa"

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
	Checks:    "a mapping between a domain type and a data object (as `ddd/pure-mapping` defines it) copies the `[]byte`, slices and maps it reads from its input into its result; a value the mapping builds, clones or decodes, and one it places in a value it encodes, share nothing",
	Severity:  SeverityWarning,
	Mechanism: MechCustom,
	Cost:      CostSSA,
	Scope:     ScopePackage,
	Analyzer:  ssaRule("ddd/convert-copy-mutable-fields", "Mappings between models copy shared storage.", checkConvertCopies),
}

type fieldStoreKey struct {
	line  int
	field string
}

func storedValueExprs(pass *analysis.Pass, decl *ast.FuncDecl, kept map[*types.Named]bool) map[fieldStoreKey]ast.Expr {
	out := map[fieldStoreKey]ast.Expr{}
	ast.Inspect(decl, func(n ast.Node) bool {
		switch n := n.(type) {
		case *ast.CompositeLit:
			if !kept[namedTypeOf(pass.TypesInfo.TypeOf(n))] {
				return true
			}
			for _, elt := range n.Elts {
				kv, ok := elt.(*ast.KeyValueExpr)
				if !ok {
					continue
				}
				key, ok := kv.Key.(*ast.Ident)
				if !ok {
					continue
				}
				out[fieldStoreKey{pass.Fset.Position(kv.Pos()).Line, key.Name}] = kv.Value
				out[fieldStoreKey{pass.Fset.Position(kv.Value.Pos()).Line, key.Name}] = kv.Value
			}
		case *ast.AssignStmt:
			for i, rhs := range n.Rhs {
				if i >= len(n.Lhs) {
					continue
				}
				sel, ok := n.Lhs[i].(*ast.SelectorExpr)
				if !ok || !kept[namedTypeOf(pass.TypesInfo.TypeOf(sel.X))] {
					continue
				}
				out[fieldStoreKey{pass.Fset.Position(n.TokPos).Line, sel.Sel.Name}] = rhs
				out[fieldStoreKey{pass.Fset.Position(rhs.Pos()).Line, sel.Sel.Name}] = rhs
			}
		}
		return true
	})
	return out
}

func checkConvertCopies(pass *analysis.Pass, m *project.Model, role project.Role) {
	s := ssaOf(pass)
	if s == nil || role.Layer != project.LayerInfrastructure {
		return
	}
	rep := newReporter(pass)
	for _, mp := range mappings(pass, m, role) {
		fnObj, ok := pass.TypesInfo.Defs[mp.decl.Name].(*types.Func)
		if !ok {
			continue
		}
		ssaFn := ssaFuncOf(s, fnObj)
		if ssaFn == nil {
			continue
		}
		kept := resultTypes(pass, mp.decl)
		tainted := paramStorageTaint(ssaFn)
		exprs := storedValueExprs(pass, mp.decl, kept)
		name := mp.decl.Name.Name
		for _, blk := range ssaFn.Blocks {
			for _, instr := range blk.Instrs {
				st, ok := instr.(*ssa.Store)
				if !ok || !tainted[st.Val] || !isMutableStorage(st.Val.Type()) {
					continue
				}
				fa, ok := st.Addr.(*ssa.FieldAddr)
				if !ok || !kept[namedTypeOf(fa.X.Type())] {
					continue
				}
				fieldName := structFieldName(fa)
				pos, label := sharedFieldSource(pass, st, fa, fieldName, exprs)
				rep.report(pos, name+" shares "+label+" ("+types.TypeString(st.Val.Type(), types.RelativeTo(pass.Pkg))+") with its copy", Guidance{
					Design:    "The domain model and the data object share one backing store, so a change on one side leaks into the other",
					Principle: "each model owns its state, and a mapping translates by value",
					Change:    "Copy the value with slices.Clone, maps.Clone or bytes.Clone",
				})
			}
		}
	}
}

func isMutableStorage(t types.Type) bool {
	if t == nil {
		return false
	}
	switch t.Underlying().(type) {
	case *types.Slice, *types.Map:
		return true
	}
	return false
}

func structFieldName(fa *ssa.FieldAddr) string {
	ptr, ok := types.Unalias(fa.X.Type()).(*types.Pointer)
	if !ok {
		return ""
	}
	st, ok := ptr.Elem().Underlying().(*types.Struct)
	if !ok || fa.Field < 0 || fa.Field >= st.NumFields() {
		return ""
	}
	return st.Field(fa.Field).Name()
}

func sharedFieldSource(pass *analysis.Pass, st *ssa.Store, fa *ssa.FieldAddr, field string, exprs map[fieldStoreKey]ast.Expr) (token.Pos, string) {
	for _, p := range []token.Pos{st.Pos(), st.Val.Pos(), fa.Pos()} {
		if !p.IsValid() {
			continue
		}
		if e, ok := exprs[fieldStoreKey{pass.Fset.Position(p).Line, field}]; ok {
			return e.Pos(), types.ExprString(e)
		}
	}
	if st.Val.Pos().IsValid() {
		return st.Val.Pos(), field
	}
	return storePos(st, fa), field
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
