package rules

import (
	"go/ast"
	"go/token"
	"go/types"

	"golang.org/x/tools/go/analysis"
	"golang.org/x/tools/go/types/typeutil"

	"github.com/go-jimu/jimu/internal/project"
)

type valueKind int

const (
	valueComputed valueKind = iota
	valueConstant
	valueElsewhere
	valueForwarded
)

// resolved is what a registered value resolves to; through and arg name the unexported function and its parameter that forward the value.
type resolved struct {
	kind    valueKind
	value   string
	through *types.Func
	arg     int
}

func resolveValue(pass *analysis.Pass, m *project.Model, e ast.Expr, stack []ast.Node, site valueSite, returns map[string]string) resolved {
	if v, ok := constString(pass, e); ok {
		return resolved{kind: valueConstant, value: v}
	}
	if call, ok := ast.Unparen(e).(*ast.CallExpr); ok && len(call.Args) == 0 {
		fn := typeutil.StaticCallee(pass.TypesInfo, call)
		if fn == nil || fn.Pkg() == nil {
			return resolved{}
		}
		if v, ok := returns[fn.FullName()]; ok {
			return resolved{kind: valueConstant, value: v}
		}
		if fn.Pkg() != pass.Pkg && m.Role(fn.Pkg().Path()).Area != project.AreaExternal {
			return resolved{kind: valueElsewhere, value: fn.FullName()}
		}
		return resolved{}
	}
	id, ok := ast.Unparen(e).(*ast.Ident)
	if !ok {
		return resolved{}
	}
	if site.symbol(m).Path == pass.Pkg.Path() && isParam(pass, id, stack) {
		return resolved{kind: valueForwarded}
	}
	if fn, arg, ok := forwardingParam(pass, id, stack); ok {
		return resolved{kind: valueForwarded, through: fn, arg: arg}
	}
	if v, ok := assignedOnce(pass, id, stack); ok {
		return resolved{kind: valueConstant, value: v}
	}
	return resolved{}
}

// forwardingParam returns the unexported function declaration that directly encloses id and the index of the parameter id names.
func forwardingParam(pass *analysis.Pass, id *ast.Ident, stack []ast.Node) (*types.Func, int, bool) {
	obj := pass.TypesInfo.Uses[id]
	for i := len(stack) - 1; i >= 0 && obj != nil; i-- {
		switch decl := stack[i].(type) {
		case *ast.FuncLit:
			return nil, 0, false
		case *ast.FuncDecl:
			fn, ok := pass.TypesInfo.Defs[decl.Name].(*types.Func)
			if !ok || fn.Exported() {
				return nil, 0, false
			}
			arg := 0
			for _, field := range decl.Type.Params.List {
				for _, name := range field.Names {
					if pass.TypesInfo.Defs[name] == obj {
						return fn, arg, true
					}
					arg++
				}
				if len(field.Names) == 0 {
					arg++
				}
			}
			return nil, 0, false
		}
	}
	return nil, 0, false
}

// assignedOnce returns the constant string a local variable holds when its declaration is its only assignment in the enclosing function declaration.
func assignedOnce(pass *analysis.Pass, id *ast.Ident, stack []ast.Node) (string, bool) {
	obj, ok := pass.TypesInfo.Uses[id].(*types.Var)
	if !ok || obj.Parent() == pass.Pkg.Scope() {
		return "", false
	}
	var body *ast.BlockStmt
	for _, n := range stack {
		if decl, ok := n.(*ast.FuncDecl); ok {
			body = decl.Body
			break
		}
	}
	if body == nil {
		return "", false
	}
	var value ast.Expr
	writes := 0
	names := func(e ast.Expr) bool {
		ident, ok := ast.Unparen(e).(*ast.Ident)
		return ok && pass.TypesInfo.ObjectOf(ident) == obj
	}
	ast.Inspect(body, func(n ast.Node) bool {
		switch n := n.(type) {
		case *ast.AssignStmt:
			for i, lhs := range n.Lhs {
				if names(lhs) {
					writes++
					if len(n.Lhs) == len(n.Rhs) {
						value = n.Rhs[i]
					}
				}
			}
		case *ast.ValueSpec:
			for i, name := range n.Names {
				if pass.TypesInfo.Defs[name] == obj {
					writes++
					if i < len(n.Values) {
						value = n.Values[i]
					}
				}
			}
		case *ast.IncDecStmt:
			if names(n.X) {
				writes += 2
			}
		case *ast.UnaryExpr:
			if n.Op == token.AND && names(n.X) {
				writes += 2
			}
		case *ast.RangeStmt:
			if n.Key != nil && names(n.Key) || n.Value != nil && names(n.Value) {
				writes += 2
			}
		}
		return true
	})
	if writes != 1 || value == nil {
		return "", false
	}
	return constString(pass, value)
}

func isParam(pass *analysis.Pass, id *ast.Ident, stack []ast.Node) bool {
	obj := pass.TypesInfo.Uses[id]
	ft, _ := enclosingFunc(stack)
	if obj == nil || ft == nil {
		return false
	}
	for _, field := range ft.Params.List {
		for _, name := range field.Names {
			if pass.TypesInfo.Defs[name] == obj {
				return true
			}
		}
	}
	return false
}

func constantReturns(pass *analysis.Pass) map[string]string {
	out := map[string]string{}
	for _, f := range pass.Files {
		for _, decl := range f.Decls {
			fd, ok := decl.(*ast.FuncDecl)
			if !ok || fd.Body == nil || len(fd.Body.List) != 1 {
				continue
			}
			ret, ok := fd.Body.List[0].(*ast.ReturnStmt)
			if !ok || len(ret.Results) != 1 {
				continue
			}
			fn, ok := pass.TypesInfo.Defs[fd.Name].(*types.Func)
			if v, isConst := constString(pass, ret.Results[0]); ok && isConst {
				out[fn.FullName()] = v
			}
		}
	}
	return out
}
