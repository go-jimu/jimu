package rules

import (
	"go/ast"
	"go/token"
	"path"
	"regexp"
	"strconv"

	"golang.org/x/tools/go/analysis"
)

var majorSuffix = regexp.MustCompile(`^v[0-9]+$`)

func importNames(f *ast.File) map[string]string {
	names := map[string]string{}
	for _, spec := range f.Imports {
		p, err := strconv.Unquote(spec.Path.Value)
		if err != nil {
			continue
		}
		name := path.Base(p)
		if majorSuffix.MatchString(name) {
			name = path.Base(path.Dir(p))
		}
		if spec.Name != nil {
			name = spec.Name.Name
		}
		names[name] = p
	}
	return names
}

func selectorOf(imports map[string]string, expr ast.Expr) (pkgPath, name string, ok bool) {
	sel, isSel := ast.Unparen(expr).(*ast.SelectorExpr)
	if !isSel {
		return "", "", false
	}
	x, isIdent := sel.X.(*ast.Ident)
	if !isIdent {
		return "", "", false
	}
	p, known := imports[x.Name]
	return p, sel.Sel.Name, known
}

func isPkgCall(imports map[string]string, call *ast.CallExpr, pkgPath string, names ...string) bool {
	p, name, ok := selectorOf(imports, call.Fun)
	if !ok || p != pkgPath {
		return false
	}
	for _, n := range names {
		if n == name {
			return true
		}
	}
	return len(names) == 0
}

func stringLit(expr ast.Expr) (string, bool) {
	lit, ok := ast.Unparen(expr).(*ast.BasicLit)
	if !ok || lit.Kind != token.STRING {
		return "", false
	}
	s, err := strconv.Unquote(lit.Value)
	return s, err == nil
}

func productionFiles(pass *analysis.Pass) []*ast.File {
	var out []*ast.File
	for _, f := range sortedFiles(pass) {
		if !isTestFile(pass, f) {
			out = append(out, f)
		}
	}
	return out
}

func funcDecls(files []*ast.File) []*ast.FuncDecl {
	var out []*ast.FuncDecl
	for _, f := range files {
		for _, d := range f.Decls {
			if fd, ok := d.(*ast.FuncDecl); ok && fd.Body != nil {
				out = append(out, fd)
			}
		}
	}
	return out
}

func reportAt(pass *analysis.Pass, pos token.Pos, found string, g Guidance) {
	pass.Reportf(pos, "%s", Message(found, g))
}
