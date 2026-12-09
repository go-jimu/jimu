package rules

import (
	"go/ast"
	"go/types"
	"strings"

	"golang.org/x/tools/go/analysis"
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

func fileName(pass *analysis.Pass, f *ast.File) string {
	name := pass.Fset.Position(f.Package).Filename
	return name[strings.LastIndexAny(name, `/\`)+1:]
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

func isRepositorySave(f *types.Func) bool {
	return f != nil && f.Name() == "Save" && isRepositoryType(recvType(f))
}

func isDispatch(f *types.Func) bool {
	return isSymbol(f, "event.Dispatcher.Dispatch", "event.Dispatcher.DispatchAll")
}
