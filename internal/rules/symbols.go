package rules

import (
	"go/ast"
	"go/types"
	"strings"

	"golang.org/x/tools/go/analysis"
	"golang.org/x/tools/go/ssa"
	"golang.org/x/tools/go/types/typeutil"

	"github.com/go-jimu/jimu/internal/project"
)

func objectSymbol(obj types.Object) project.Symbol {
	if f, ok := obj.(*types.Func); obj == nil || (ok && f == nil) || obj.Pkg() == nil {
		return project.Symbol{}
	}
	name := obj.Name()
	if f, ok := obj.(*types.Func); ok {
		f = f.Origin()
		if recv := f.Signature().Recv(); recv != nil {
			if n := namedTypeOf(recv.Type()); n != nil {
				name = n.Obj().Name() + "." + name
			}
		}
	}
	return project.Symbol{Path: obj.Pkg().Path(), Name: name}
}

func isSymbol(obj types.Object, names ...string) bool {
	got := objectSymbol(obj)
	if got.Path == "" {
		return false
	}
	for _, name := range names {
		if s, ok := project.LookupSymbol(name); ok && s == got {
			return true
		}
	}
	return false
}

func namedTypeOf(t types.Type) *types.Named {
	t = types.Unalias(t)
	for p, ok := t.(*types.Pointer); ok; p, ok = t.(*types.Pointer) {
		t = types.Unalias(p.Elem())
	}
	if n, ok := t.(*types.Named); ok {
		return n.Origin()
	}
	return nil
}

func isNamedSymbol(t types.Type, name string) bool {
	n := namedTypeOf(t)
	return n != nil && isSymbol(n.Obj(), name)
}

func calleeOf(info *types.Info, call *ast.CallExpr) types.Object {
	if info == nil {
		return nil
	}
	return typeutil.Callee(info, call)
}

func isTestFile(pass *analysis.Pass, f *ast.File) bool {
	return strings.HasSuffix(pass.Fset.Position(f.Package).Filename, "_test.go")
}

func inModule(m *project.Model, path string) bool {
	return path == m.Module || strings.HasPrefix(path, m.Module+"/")
}

func isRepositoryType(t types.Type) bool {
	n := namedTypeOf(t)
	return n != nil && strings.HasSuffix(n.Obj().Name(), "Repository")
}

func recvType(f *types.Func) types.Type {
	if f == nil {
		return nil
	}
	if recv := f.Origin().Signature().Recv(); recv != nil {
		return recv.Type()
	}
	return nil
}

// siteRecv returns the static type of the value a method call is made on, such as the composed interface whose embedded interface declares the method, or nil for a function call.
func siteRecv(common *ssa.CallCommon) types.Type {
	if common.IsInvoke() {
		return common.Value.Type()
	}
	if f := calleeFunc(common); f != nil && f.Signature().Recv() != nil && len(common.Args) > 0 {
		return common.Args[0].Type()
	}
	return nil
}

func methodName(call ssa.CallInstruction) string {
	return calleeFunc(call.Common()).Name()
}

func siteName(common *ssa.CallCommon) string {
	f := calleeFunc(common)
	if n := namedTypeOf(siteRecv(common)); f != nil && n != nil && n.Obj().Pkg() != nil {
		return n.Obj().Pkg().Name() + "." + n.Obj().Name() + "." + f.Name()
	}
	return callName(f)
}

// isRepositoryWrite reports whether common changes what a Repository stores: Save, or a method of a Repository declared in domain that has the signature of a write.
func isRepositoryWrite(m *project.Model, common *ssa.CallCommon) bool {
	f := calleeFunc(common)
	if f == nil {
		return false
	}
	for _, t := range []types.Type{siteRecv(common), recvType(f)} {
		if !isRepositoryType(t) {
			continue
		}
		if _, ok := domainRepository(m, namedTypeOf(t).Obj()); f.Name() == "Save" || ok && hasWriteSignature(f) {
			return true
		}
	}
	return false
}

// writesSeveral reports whether common is a Repository write that takes a slice of aggregates.
func writesSeveral(m *project.Model, common *ssa.CallCommon) bool {
	if !isRepositoryWrite(m, common) || calleeFunc(common).Signature().Params().Len() < 2 {
		return false
	}
	list, ok := calleeFunc(common).Signature().Params().At(1).Type().Underlying().(*types.Slice)
	return ok && isAggregate(m, list.Elem())
}

// hasWriteSignature reports whether f takes a ctx and then an aggregate by pointer or an ID, and returns only an error.
func hasWriteSignature(f *types.Func) bool {
	params, results := f.Signature().Params(), f.Signature().Results()
	return params.Len() > 1 && isContext(params.At(0).Type()) && isPointerOrID(params.At(1).Type()) &&
		results.Len() == 1 && isErrorType(results.At(0).Type())
}

// isPointerOrID reports whether t is a pointer or a basic type, or a slice of those.
func isPointerOrID(t types.Type) bool {
	switch t := t.Underlying().(type) {
	case *types.Pointer, *types.Basic:
		return true
	case *types.Slice:
		return isPointerOrID(t.Elem())
	}
	return false
}

func isDispatch(f *types.Func) bool {
	return isSymbol(f, "event.Dispatcher.Dispatch", "event.Dispatcher.DispatchAll") || restatesDispatcher(f)
}

// restatesDispatcher reports whether f is an interface method with the name and signature of event.Dispatcher.Dispatch or DispatchAll.
func restatesDispatcher(f *types.Func) bool {
	if f == nil {
		return false
	}
	sig := f.Signature()
	if sig.Recv() == nil || !types.IsInterface(sig.Recv().Type()) || sig.Variadic() || sig.Params().Len() != 2 || sig.Results().Len() != 1 {
		return false
	}
	if !isContext(sig.Params().At(0).Type()) || !isErrorType(sig.Results().At(0).Type()) {
		return false
	}
	arg := types.Unalias(sig.Params().At(1).Type())
	switch f.Name() {
	case "Dispatch":
		return isEventInterface(arg)
	case "DispatchAll":
		s, ok := arg.(*types.Slice)
		return ok && isEventInterface(s.Elem())
	}
	return false
}

func isEventInterface(t types.Type) bool {
	n, ok := types.Unalias(t).(*types.Named)
	return ok && isSymbol(n.Obj(), "event.Event")
}
