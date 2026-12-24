package rules

import (
	"go/ast"
	"go/types"
	"strings"

	"golang.org/x/tools/go/analysis"

	"github.com/go-jimu/jimu/internal/project"
)

type providedHandler struct {
	arg       ast.Expr
	name      string
	result    types.Type
	rawResult types.Type
}

type fxGraph struct {
	provided  []providedHandler
	decorated map[types.Type][]types.Type
	bound     []types.Type
}

func buildFxGraph(pass *analysis.Pass, m *project.Model, files []*ast.File) *fxGraph {
	g := &fxGraph{decorated: map[types.Type][]types.Type{}}
	for _, f := range files {
		ast.Inspect(f, func(n ast.Node) bool {
			call, ok := n.(*ast.CallExpr)
			if !ok {
				return true
			}
			callee := calleeOf(pass.TypesInfo, call)
			for _, arg := range call.Args {
				switch {
				case isSymbol(callee, "fx.Provide"):
					g.provided = append(g.provided, extractProvidedHandlers(pass, m, arg)...)
				case isFxSymbol(callee, "Decorate"):
					recordDecoration(pass, arg, g.decorated)
				}
				g.bound = append(g.bound, extractBoundTypes(pass, files, arg, map[*types.Func]bool{})...)
			}
			return true
		})
	}
	return g
}

func (g *fxGraph) isBound(p providedHandler) bool {
	if containsType(g.bound, p.result) || (p.rawResult != nil && containsType(g.bound, p.rawResult)) {
		return true
	}
	for from, tos := range g.decorated {
		if types.Identical(from, p.result) || (p.rawResult != nil && types.Identical(from, p.rawResult)) {
			for _, to := range tos {
				if containsType(g.bound, to) {
					return true
				}
			}
		}
	}
	return false
}

func isFxSymbol(obj types.Object, name string) bool {
	return obj != nil && obj.Pkg() != nil && obj.Pkg().Path() == fxPath && obj.Name() == name
}

func extractProvidedHandlers(pass *analysis.Pass, m *project.Model, arg ast.Expr) []providedHandler {
	target, asTypes := unwrapAnnotate(pass.TypesInfo, arg)
	sig, name, ok := constructorInfo(pass.TypesInfo, m, target)
	if !ok || sig == nil || sig.Results().Len() == 0 {
		return nil
	}
	var out []providedHandler
	for i := range sig.Results().Len() {
		res := sig.Results().At(i).Type()
		if isErrorType(res) {
			continue
		}
		if embedsFxStruct(res, "Out") {
			for _, fieldType := range fxStructFields(res) {
				if isHandlerType(m, fieldType, pass.Pkg) {
					out = append(out, providedHandler{arg: arg, name: name, result: fieldType, rawResult: fieldType})
				}
			}
			continue
		}
		if !isHandlerType(m, res, pass.Pkg) {
			continue
		}
		if len(asTypes) > 0 {
			for _, as := range asTypes {
				out = append(out, providedHandler{arg: arg, name: name, result: as, rawResult: res})
			}
			continue
		}
		out = append(out, providedHandler{arg: arg, name: name, result: res, rawResult: res})
	}
	return out
}

func unwrapAnnotate(info *types.Info, expr ast.Expr) (ast.Expr, []types.Type) {
	call, ok := ast.Unparen(expr).(*ast.CallExpr)
	if !ok || len(call.Args) == 0 {
		return expr, nil
	}
	if !isFxSymbol(calleeOf(info, call), "Annotate") {
		return expr, nil
	}
	var asTypes []types.Type
	for _, ann := range call.Args[1:] {
		ac, ok := ast.Unparen(ann).(*ast.CallExpr)
		if !ok || !isFxSymbol(calleeOf(info, ac), "As") {
			continue
		}
		for _, a := range ac.Args {
			if isFxSelfCall(info, a) {
				continue
			}
			if t := fxAsTargetType(info, a); t != nil {
				asTypes = append(asTypes, t)
			}
		}
	}
	return call.Args[0], asTypes
}

func isFxSelfCall(info *types.Info, expr ast.Expr) bool {
	call, ok := ast.Unparen(expr).(*ast.CallExpr)
	return ok && isFxSymbol(calleeOf(info, call), "Self")
}

func fxAsTargetType(info *types.Info, expr ast.Expr) types.Type {
	t := info.TypeOf(expr)
	if t == nil {
		return nil
	}
	if ptr, ok := types.Unalias(t).(*types.Pointer); ok {
		return ptr.Elem()
	}
	return t
}

func constructorInfo(info *types.Info, m *project.Model, expr ast.Expr) (*types.Signature, string, bool) {
	if fn, ok := referencedFunc(info, expr); ok {
		if fn.Pkg() == nil || !inModule(m, fn.Pkg().Path()) {
			return nil, "", false
		}
		return fn.Signature(), fn.Pkg().Name() + "." + fn.Name(), true
	}
	if lit, ok := ast.Unparen(expr).(*ast.FuncLit); ok {
		sig, _ := info.TypeOf(lit).(*types.Signature)
		return sig, "func literal", sig != nil
	}
	return nil, "", false
}

func embedsFxStruct(t types.Type, name string) bool {
	t = types.Unalias(t)
	if ptr, ok := t.(*types.Pointer); ok {
		t = types.Unalias(ptr.Elem())
	}
	st, ok := t.Underlying().(*types.Struct)
	if !ok {
		return false
	}
	for f := range st.Fields() {
		if f.Embedded() && (isFxSymbol(writtenName(f.Type()), name) || embedsFxStruct(f.Type(), name)) {
			return true
		}
	}
	return false
}

// writtenName returns the type name t is written with: an alias's own, as fx.In and fx.Out are aliases of dig's types.
func writtenName(t types.Type) types.Object {
	switch t := t.(type) {
	case *types.Alias:
		return t.Obj()
	case *types.Named:
		return t.Obj()
	}
	return nil
}

func fxStructFields(t types.Type) []types.Type {
	t = types.Unalias(t)
	if ptr, ok := t.(*types.Pointer); ok {
		t = types.Unalias(ptr.Elem())
	}
	st, ok := t.Underlying().(*types.Struct)
	if !ok {
		return nil
	}
	var out []types.Type
	for f := range st.Fields() {
		if f.Embedded() {
			out = append(out, fxStructFields(f.Type())...)
			continue
		}
		if f.Exported() {
			out = append(out, f.Type())
		}
	}
	return out
}

func recordDecoration(pass *analysis.Pass, arg ast.Expr, dst map[types.Type][]types.Type) {
	target, _ := unwrapAnnotate(pass.TypesInfo, arg)
	var sig *types.Signature
	if fn, ok := referencedFunc(pass.TypesInfo, target); ok {
		sig = fn.Signature()
	} else if lit, ok := ast.Unparen(target).(*ast.FuncLit); ok {
		sig, _ = pass.TypesInfo.TypeOf(lit).(*types.Signature)
	}
	if sig == nil {
		return
	}
	for i := range sig.Params().Len() {
		pt := sig.Params().At(i).Type()
		for j := range sig.Results().Len() {
			rt := sig.Results().At(j).Type()
			if !isErrorType(rt) {
				dst[pt] = append(dst[pt], rt)
			}
		}
	}
}

// extractBoundTypes returns the types that the function handed over as arg passes to a registration function or, when it is itself one of another package, the types it takes.
func extractBoundTypes(pass *analysis.Pass, files []*ast.File, arg ast.Expr, seen map[*types.Func]bool) []types.Type {
	var body *ast.BlockStmt
	switch e := ast.Unparen(arg).(type) {
	case *ast.FuncLit:
		body = e.Body
	default:
		if fn, ok := referencedFunc(pass.TypesInfo, e); ok {
			orig := fn.Origin()
			if orig.Pkg() != pass.Pkg && handlerRegistration.MatchString(orig.Name()) {
				return takenTypes(orig.Signature())
			}
			if !seen[orig] {
				seen[orig] = true
				body = localFuncBody(pass, files, orig)
			}
		}
	}
	if body == nil {
		return nil
	}
	provenance := localVarTypes(pass.TypesInfo, body)
	var out []types.Type
	ast.Inspect(body, func(n ast.Node) bool {
		call, ok := n.(*ast.CallExpr)
		if !ok {
			return true
		}
		callee := calleeOf(pass.TypesInfo, call)
		if callee == nil {
			return true
		}
		fn, isFunc := callee.(*types.Func)
		var orig *types.Func
		if isFunc {
			orig = fn.Origin()
		}
		registers := handlerRegistration.MatchString(callee.Name()) ||
			(orig != nil && orig.Pkg() == pass.Pkg && helperRegisters(pass, files, orig, map[*types.Func]bool{}))
		if registers {
			for _, a := range call.Args {
				out = append(out, exprAndProvenanceTypes(pass.TypesInfo, a, provenance)...)
			}
		}
		if orig != nil && orig.Pkg() == pass.Pkg && !seen[orig] {
			out = append(out, extractBoundTypes(pass, files, call.Fun, seen)...)
		}
		return true
	})
	return out
}

// takenTypes returns the types a function with signature sig takes, the fields of an fx.In struct included.
func takenTypes(sig *types.Signature) []types.Type {
	var out []types.Type
	for v := range sig.Params().Variables() {
		out = append(out, v.Type())
		if embedsFxStruct(v.Type(), "In") {
			out = append(out, fxStructFields(v.Type())...)
		}
	}
	return out
}

func localFuncBody(pass *analysis.Pass, files []*ast.File, fn *types.Func) *ast.BlockStmt {
	for _, fd := range funcDecls(files) {
		if pass.TypesInfo.Defs[fd.Name] == fn {
			return fd.Body
		}
	}
	return nil
}

func helperRegisters(pass *analysis.Pass, files []*ast.File, fn *types.Func, seen map[*types.Func]bool) bool {
	orig := fn.Origin()
	if seen[orig] {
		return false
	}
	seen[orig] = true
	body := localFuncBody(pass, files, orig)
	if body == nil {
		return false
	}
	found := false
	ast.Inspect(body, func(n ast.Node) bool {
		if found {
			return false
		}
		call, ok := n.(*ast.CallExpr)
		if !ok {
			return true
		}
		callee := calleeOf(pass.TypesInfo, call)
		if callee == nil {
			return true
		}
		if handlerRegistration.MatchString(callee.Name()) {
			found = true
			return false
		}
		if sub, ok := callee.(*types.Func); ok && sub.Pkg() == pass.Pkg && helperRegisters(pass, files, sub, seen) {
			found = true
			return false
		}
		return true
	})
	return found
}

func localVarTypes(info *types.Info, body *ast.BlockStmt) map[*types.Var][]types.Type {
	out := map[*types.Var][]types.Type{}
	ast.Inspect(body, func(n ast.Node) bool {
		switch s := n.(type) {
		case *ast.AssignStmt:
			if len(s.Lhs) == len(s.Rhs) {
				for i, lhs := range s.Lhs {
					recordVarProvenance(info, lhs, s.Rhs[i], out)
				}
			} else if len(s.Rhs) == 1 {
				for _, lhs := range s.Lhs {
					recordVarProvenance(info, lhs, s.Rhs[0], out)
				}
			}
		case *ast.ValueSpec:
			if len(s.Names) == len(s.Values) {
				for i, name := range s.Names {
					recordVarProvenance(info, name, s.Values[i], out)
				}
			} else if len(s.Values) == 1 {
				for _, name := range s.Names {
					recordVarProvenance(info, name, s.Values[0], out)
				}
			}
		}
		return true
	})
	return out
}

func recordVarProvenance(info *types.Info, lhs ast.Expr, rhs ast.Expr, out map[*types.Var][]types.Type) {
	id, ok := ast.Unparen(lhs).(*ast.Ident)
	if !ok {
		return
	}
	v, ok := info.Defs[id].(*types.Var)
	if !ok {
		v, ok = info.Uses[id].(*types.Var)
		if !ok {
			return
		}
	}
	out[v] = append(out[v], exprAndProvenanceTypes(info, rhs, out)...)
}

func exprAndProvenanceTypes(info *types.Info, expr ast.Expr, provenance map[*types.Var][]types.Type) []types.Type {
	var out []types.Type
	ast.Inspect(expr, func(node ast.Node) bool {
		if id, ok := node.(*ast.Ident); ok {
			if v, ok := info.Uses[id].(*types.Var); ok {
				out = append(out, provenance[v]...)
			}
		}
		if e, ok := node.(ast.Expr); ok {
			if t := info.TypeOf(e); t != nil {
				out = append(out, t)
			}
		}
		return true
	})
	return out
}

func flattenOptionArgs(imports map[string]string, vars map[string]ast.Expr, args []ast.Expr, seen map[string]bool) []ast.Expr {
	var out []ast.Expr
	for _, arg := range args {
		e := ast.Unparen(arg)
		if call, ok := e.(*ast.CallExpr); ok && isPkgCall(imports, call, fxPath, "Options") {
			out = append(out, flattenOptionArgs(imports, vars, call.Args, seen)...)
			continue
		}
		if id, ok := e.(*ast.Ident); ok {
			if rhs, found := vars[id.Name]; found && !seen[id.Name] {
				seen[id.Name] = true
				out = append(out, flattenOptionArgs(imports, vars, []ast.Expr{rhs}, seen)...)
				delete(seen, id.Name)
				continue
			}
		}
		out = append(out, arg)
	}
	return out
}

func localOptionVars(files []*ast.File) map[string]ast.Expr {
	out := map[string]ast.Expr{}
	for _, f := range files {
		for _, d := range f.Decls {
			gd, ok := d.(*ast.GenDecl)
			if !ok {
				continue
			}
			for _, spec := range gd.Specs {
				vs, ok := spec.(*ast.ValueSpec)
				if !ok || len(vs.Names) != len(vs.Values) {
					continue
				}
				for i, name := range vs.Names {
					out[name.Name] = vs.Values[i]
				}
			}
		}
	}
	return out
}

func isLifecycleOrModule(imports map[string]string, pkgPath string, arg ast.Expr) (isLifecycle, isModule bool) {
	p, name, ok := selectorOf(imports, arg)
	if !ok {
		return false, false
	}
	if p == pkgPath && name == "Lifecycle" {
		return true, false
	}
	return false, strings.HasSuffix(name, "Module")
}
