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
			switch {
			case isSymbol(callee, "fx.Provide"):
				for _, arg := range call.Args {
					g.provided = append(g.provided, extractProvidedHandlers(pass, m, arg)...)
				}
			case isFxCall(callee, "Decorate"):
				for _, arg := range call.Args {
					recordDecoration(pass, arg, g.decorated)
				}
			case isSymbol(callee, "fx.Invoke"):
				for _, arg := range call.Args {
					g.bound = append(g.bound, extractBoundTypes(pass, files, arg, map[*types.Func]bool{})...)
				}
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

func isFxCall(callee types.Object, name string) bool {
	return callee != nil && callee.Pkg() != nil && callee.Pkg().Path() == fxPath && callee.Name() == name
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
				if isHandlerType(fieldType, pass.Pkg) {
					out = append(out, providedHandler{arg: arg, name: name, result: fieldType, rawResult: fieldType})
				}
			}
			continue
		}
		if !isHandlerType(res, pass.Pkg) {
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
	if !isFxCall(calleeOf(info, call), "Annotate") {
		return expr, nil
	}
	var asTypes []types.Type
	for _, ann := range call.Args[1:] {
		ac, ok := ast.Unparen(ann).(*ast.CallExpr)
		if !ok || !isFxCall(calleeOf(info, ac), "As") {
			continue
		}
		for _, a := range ac.Args {
			if t := fxAsTargetType(info, a); t != nil {
				asTypes = append(asTypes, t)
			}
		}
	}
	return call.Args[0], asTypes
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
		if !f.Embedded() {
			continue
		}
		n := namedTypeOf(f.Type())
		if n != nil && n.Obj().Pkg() != nil && n.Obj().Pkg().Path() == fxPath && n.Obj().Name() == name {
			return true
		}
		if embedsFxStruct(f.Type(), name) {
			return true
		}
	}
	return false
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
			n := namedTypeOf(f.Type())
			if n != nil && n.Obj().Pkg() != nil && n.Obj().Pkg().Path() == fxPath && (n.Obj().Name() == "Out" || n.Obj().Name() == "In") {
				continue
			}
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

func extractBoundTypes(pass *analysis.Pass, files []*ast.File, arg ast.Expr, seen map[*types.Func]bool) []types.Type {
	target, _ := unwrapAnnotate(pass.TypesInfo, arg)
	var body *ast.BlockStmt
	switch e := ast.Unparen(target).(type) {
	case *ast.FuncLit:
		body = e.Body
	default:
		if fn, ok := referencedFunc(pass.TypesInfo, e); ok && !seen[fn] {
			seen[fn] = true
			for _, fd := range funcDecls(files) {
				if pass.TypesInfo.Defs[fd.Name] == fn {
					body = fd.Body
					break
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
		if callee == nil {
			return true
		}
		if handlerRegistration.MatchString(callee.Name()) {
			for _, a := range call.Args {
				ast.Inspect(a, func(node ast.Node) bool {
					if e, ok := node.(ast.Expr); ok {
						if t := pass.TypesInfo.TypeOf(e); t != nil {
							out = append(out, t)
						}
					}
					return true
				})
			}
			return true
		}
		if fn, ok := callee.(*types.Func); ok && fn.Pkg() == pass.Pkg && !seen[fn] {
			out = append(out, extractBoundTypes(pass, files, call.Fun, seen)...)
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
