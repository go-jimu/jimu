package rules

import (
	"go/ast"
	"go/types"
	"path/filepath"
	"strings"

	"golang.org/x/tools/go/analysis"

	"github.com/go-jimu/jimu/internal/project"
)

// sourceFile is a file of the service under analysis with the role of its package.
type sourceFile struct {
	File *ast.File
	Source
}

func moduleFiles(pass *analysis.Pass, m *project.Model) []sourceFile {
	pkgPath := strings.TrimSuffix(pass.Pkg.Path(), "_test")
	role := m.Role(pkgPath)
	if role.Area == project.AreaExternal || strings.HasSuffix(pkgPath, ".test") {
		return nil
	}
	rel := strings.TrimPrefix(strings.TrimPrefix(pkgPath, m.Module), "/")
	if rel == "" {
		rel = "."
	}
	var out []sourceFile
	for _, f := range sortedFiles(pass) {
		name := pass.Fset.Position(f.Package).Filename
		if !inside(m.Root, name) {
			continue
		}
		out = append(out, sourceFile{File: f, Source: Source{
			Path: pkgPath, Rel: rel, Role: role, File: filepath.Base(name), Test: strings.HasSuffix(name, "_test.go"),
		}})
	}
	return out
}

func inspectWithStack(f *ast.File, visit func(n ast.Node, stack []ast.Node)) {
	var stack []ast.Node
	ast.Inspect(f, func(n ast.Node) bool {
		if n == nil {
			stack = stack[:len(stack)-1]
			return false
		}
		visit(n, stack)
		stack = append(stack, n)
		return true
	})
}

func symbolOf(obj types.Object) (project.Symbol, bool) {
	if obj == nil || obj.Pkg() == nil {
		return project.Symbol{}, false
	}
	switch o := obj.(type) {
	case *types.Func:
		o = o.Origin()
		if recv := o.Signature().Recv(); recv != nil {
			named, ok := namedOf(recv.Type())
			if !ok {
				return project.Symbol{}, false
			}
			return project.Symbol{Path: o.Pkg().Path(), Name: named.Obj().Name() + "." + o.Name()}, true
		}
	case *types.PkgName:
		return project.Symbol{}, false
	}
	if obj.Parent() != obj.Pkg().Scope() {
		return project.Symbol{}, false
	}
	return project.Symbol{Path: obj.Pkg().Path(), Name: obj.Name()}, true
}

func namedOf(t types.Type) (*types.Named, bool) {
	if p, ok := types.Unalias(t).(*types.Pointer); ok {
		t = p.Elem()
	}
	named, ok := types.Unalias(t).(*types.Named)
	return named, ok
}

func isNamed(t types.Type, path, name string) bool {
	named, ok := namedOf(t)
	return ok && named.Obj().Pkg() != nil && named.Obj().Pkg().Path() == path && named.Obj().Name() == name
}

func knownSymbols(names ...string) map[project.Symbol]string {
	out := make(map[project.Symbol]string, len(names))
	for _, name := range names {
		s, ok := project.LookupSymbol(name)
		if !ok {
			panic("rules: unknown symbol " + name + "; register it in internal/project/known.go")
		}
		out[s] = name
	}
	return out
}

func enclosingFunc(stack []ast.Node) (*ast.FuncType, *ast.BlockStmt) {
	for i := len(stack) - 1; i >= 0; i-- {
		switch fn := stack[i].(type) {
		case *ast.FuncLit:
			return fn.Type, fn.Body
		case *ast.FuncDecl:
			return fn.Type, fn.Body
		}
	}
	return nil, nil
}
