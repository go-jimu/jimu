package rules

import (
	"go/ast"
	"go/token"
	"go/types"
	"path"
	"strings"

	"golang.org/x/tools/go/analysis"

	"github.com/go-jimu/jimu/internal/project"
)

// symbolUse is one reference to a matched symbol in the package under analysis.
type symbolUse struct {
	Name   string
	Object types.Object
	Expr   ast.Expr
	Call   *ast.CallExpr
	Stack  []ast.Node
}

// symbolFinding is a diagnostic a row's check derives from a use.
type symbolFinding struct {
	Pos   token.Pos
	Found string
	Guidance
}

// symbolRow is one row of the symbol policy table: uses of matching symbols in sources where reports are diagnostics.
type symbolRow struct {
	match func(*project.Model, types.Object) (string, bool)
	where func(Source) bool
	tests bool
	check func(*analysis.Pass, Source, symbolUse) []symbolFinding
	guide func(Source, symbolUse) Guidance
	Guidance
}

func (r symbolRow) findings(pass *analysis.Pass, s Source, u symbolUse) []symbolFinding {
	if r.check != nil {
		return r.check(pass, s, u)
	}
	verb := " uses "
	if u.Call != nil {
		verb = " calls "
	}
	g := r.Guidance
	if r.guide != nil {
		g = r.guide(s, u)
	}
	return []symbolFinding{{Pos: u.Expr.Pos(), Found: s.Rel + verb + u.Name, Guidance: g}}
}

func symbolPolicy(id, doc string, rows []symbolRow) func(*project.Model) *analysis.Analyzer {
	return func(m *project.Model) *analysis.Analyzer {
		return &analysis.Analyzer{
			Name:             analyzerName(id),
			Doc:              doc,
			RunDespiteErrors: true,
			Run: func(pass *analysis.Pass) (any, error) {
				runSymbolPolicy(pass, m, rows)
				return nil, nil
			},
		}
	}
}

func runSymbolPolicy(pass *analysis.Pass, m *project.Model, rows []symbolRow) {
	if pass.TypesInfo == nil {
		return
	}
	for _, f := range moduleFiles(pass, m) {
		inspectWithStack(f.File, func(n ast.Node, stack []ast.Node) {
			id, ok := n.(*ast.Ident)
			if !ok {
				return
			}
			obj := pass.TypesInfo.Uses[id]
			if obj == nil {
				return
			}
			for _, r := range rows {
				if f.Test && !r.tests || !r.where(f.Source) {
					continue
				}
				name, ok := r.match(m, obj)
				if !ok {
					continue
				}
				for _, found := range r.findings(pass, f.Source, use(name, obj, id, stack)) {
					pass.Report(analysis.Diagnostic{Pos: found.Pos, Message: Message(found.Found, found.Guidance)})
				}
				return
			}
		})
	}
}

func use(name string, obj types.Object, id *ast.Ident, stack []ast.Node) symbolUse {
	u := symbolUse{Name: name, Object: obj, Expr: id, Stack: stack}
	parent := len(stack) - 1
	if sel, ok := stack[parent].(*ast.SelectorExpr); ok && sel.Sel == id {
		u.Expr = sel
		parent--
	}
	if parent < 0 {
		return u
	}
	fun := u.Expr
	if ix, ok := stack[parent].(*ast.IndexExpr); ok && ix.X == u.Expr {
		fun = ix
		parent--
	} else if ix, ok := stack[parent].(*ast.IndexListExpr); ok && ix.X == u.Expr {
		fun = ix
		parent--
	}
	if parent >= 0 {
		if call, ok := stack[parent].(*ast.CallExpr); ok && call.Fun == fun {
			u.Call = call
		}
	}
	return u
}

func known(names ...string) func(*project.Model, types.Object) (string, bool) {
	match := knownName(names...)
	return func(m *project.Model, obj types.Object) (string, bool) {
		name, ok := match(obj)
		if !ok || !m.Recognises(obj.Pkg().Path()) {
			return "", false
		}
		return name, true
	}
}

func knownName(names ...string) func(types.Object) (string, bool) {
	table := knownSymbols(names...)
	return func(obj types.Object) (string, bool) {
		s, ok := symbolOf(obj)
		if !ok {
			return "", false
		}
		name, ok := table[s]
		return name, ok
	}
}

func stdSymbols(pkg string, names ...string) func(*project.Model, types.Object) (string, bool) {
	table := make(map[project.Symbol]string, len(names))
	for _, n := range names {
		table[project.Symbol{Path: pkg, Name: n}] = path.Base(pkg) + "." + n
	}
	return func(_ *project.Model, obj types.Object) (string, bool) {
		s, ok := symbolOf(obj)
		if !ok {
			return "", false
		}
		name, ok := table[s]
		return name, ok
	}
}

func eitherSymbol(matchers ...func(*project.Model, types.Object) (string, bool)) func(*project.Model, types.Object) (string, bool) {
	return func(m *project.Model, obj types.Object) (string, bool) {
		for _, match := range matchers {
			if name, ok := match(m, obj); ok {
				return name, true
			}
		}
		return "", false
	}
}

// componentTypes matches the package-level types of the go-jimu/components package at sub.
func componentTypes(sub string) func(*project.Model, types.Object) (string, bool) {
	path := project.ComponentsModule + "/" + sub
	return func(m *project.Model, obj types.Object) (string, bool) {
		tn, ok := obj.(*types.TypeName)
		if !ok || tn.Pkg() == nil || tn.Pkg().Path() != path || tn.Parent() != tn.Pkg().Scope() || !m.Recognises(path) {
			return "", false
		}
		return tn.Pkg().Name() + "." + tn.Name(), true
	}
}

func domainRepository(m *project.Model, obj types.Object) (string, bool) {
	tn, ok := obj.(*types.TypeName)
	if !ok || tn.Pkg() == nil || tn.Parent() != tn.Pkg().Scope() || !types.IsInterface(tn.Type()) {
		return "", false
	}
	role := m.Role(tn.Pkg().Path())
	if role.Area != project.AreaBusiness || role.Layer != project.LayerDomain || !strings.HasSuffix(tn.Name(), "Repository") {
		return "", false
	}
	return tn.Pkg().Name() + "." + tn.Name(), true
}
