package rules

import (
	"fmt"
	"go/ast"
	"go/token"
	"go/types"
	"path/filepath"
	"reflect"
	"sort"
	"strings"

	"golang.org/x/tools/go/analysis"
	"golang.org/x/tools/go/types/typeutil"

	"github.com/go-jimu/jimu/internal/project"
)

// valueSite is where a registered value is written: argument arg of a call, or field of a composite literal.
type valueSite struct {
	symbol func(*project.Model) project.Symbol
	label  string
	arg    int
	field  string
}

// registryRow describes one registered value: its sites, its format and the guidance for each finding.
type registryRow struct {
	what     string
	sites    []valueSite
	format   func(context, value string) (Guidance, bool)
	constant Guidance
	unique   Guidance
	local    func(*analysis.Pass, *project.Model)
}

// registration is one registered value found in a package; Callee is set when a function in another package returns the value.
type registration struct {
	Value    string
	Callee   string
	Site     string
	Rel      string
	Context  string
	Position token.Position
}

// registryFacts are what a package contributes to the global uniqueness check.
type registryFacts struct {
	Values  []registration
	Returns map[string]string
}

func callSite(name string, arg int) valueSite {
	s := mustSymbol(name)
	return valueSite{symbol: func(*project.Model) project.Symbol { return s }, label: name, arg: arg}
}

func fieldSite(name, field string) valueSite {
	s := mustSymbol(name)
	return valueSite{symbol: func(*project.Model) project.Symbol { return s }, label: name + "." + field, field: field}
}

func moduleFieldSite(rel, name, field string) valueSite {
	return valueSite{symbol: func(m *project.Model) project.Symbol {
		return project.Symbol{Path: m.Module + "/" + rel, Name: name}
	}, label: "pkg." + name + "." + field, field: field}
}

func moduleCallSite(rel, name string, arg int) valueSite {
	return valueSite{symbol: func(m *project.Model) project.Symbol {
		return project.Symbol{Path: m.Module + "/" + rel, Name: name}
	}, label: "pkg." + name, arg: arg}
}

func mustSymbol(name string) project.Symbol {
	s, ok := project.LookupSymbol(name)
	if !ok {
		panic("rules: unknown symbol " + name + "; register it in internal/project/known.go")
	}
	return s
}

func registeredValues(id, doc string, row registryRow) func(*project.Model) *analysis.Analyzer {
	return func(m *project.Model) *analysis.Analyzer {
		return &analysis.Analyzer{
			Name:             analyzerName(id),
			Doc:              doc,
			RunDespiteErrors: true,
			ResultType:       reflect.TypeFor[*registryFacts](),
			Run: func(pass *analysis.Pass) (any, error) {
				if row.local != nil {
					row.local(pass, m)
				}
				if pass.TypesInfo == nil {
					return &registryFacts{}, nil
				}
				return collectValues(pass, m, row), nil
			},
		}
	}
}

func collectValues(pass *analysis.Pass, m *project.Model, row registryRow) *registryFacts {
	facts := &registryFacts{Returns: constantReturns(pass)}
	sites := make(map[project.Symbol]valueSite, len(row.sites))
	for _, s := range row.sites {
		sites[s.symbol(m)] = s
	}
	for _, f := range moduleFiles(pass, m) {
		if f.Test {
			continue
		}
		inspectWithStack(f.File, func(n ast.Node, stack []ast.Node) {
			site, value, ok := siteValue(pass, sites, n)
			if !ok {
				return
			}
			r := registration{Site: site.label, Rel: f.Rel, Context: f.Role.Context, Position: pass.Fset.Position(value.Pos())}
			switch resolved := resolveValue(pass, m, value, stack, site, facts.Returns); resolved.kind {
			case valueConstant:
				r.Value = resolved.value
				if g, bad := checkFormat(row, r); bad {
					pass.Reportf(value.Pos(), "%s", Message(fmt.Sprintf("%s registers %s %q with %s", f.Rel, row.what, r.Value, site.label), g))
				}
			case valueElsewhere:
				r.Callee = resolved.value
			case valueForwarded:
				return
			default:
				pass.Reportf(value.Pos(), "%s", Message(fmt.Sprintf("%s passes a computed %s to %s", f.Rel, row.what, site.label), row.constant))
				return
			}
			facts.Values = append(facts.Values, r)
		})
	}
	return facts
}

func checkFormat(row registryRow, r registration) (Guidance, bool) {
	if row.format == nil {
		return Guidance{}, false
	}
	return row.format(r.Context, r.Value)
}

func siteValue(pass *analysis.Pass, sites map[project.Symbol]valueSite, n ast.Node) (valueSite, ast.Expr, bool) {
	switch e := n.(type) {
	case *ast.CallExpr:
		fn, ok := typeutil.Callee(pass.TypesInfo, e).(*types.Func)
		if !ok {
			return valueSite{}, nil, false
		}
		sym, ok := symbolOf(fn)
		site, found := sites[sym]
		if !ok || !found || site.field != "" || len(e.Args) <= site.arg {
			return valueSite{}, nil, false
		}
		return site, e.Args[site.arg], true
	case *ast.CompositeLit:
		named, ok := namedOf(pass.TypesInfo.TypeOf(e))
		if !ok || named.Obj().Pkg() == nil {
			return valueSite{}, nil, false
		}
		site, found := sites[project.Symbol{Path: named.Obj().Pkg().Path(), Name: named.Obj().Name()}]
		if !found || site.field == "" {
			return valueSite{}, nil, false
		}
		value, ok := fieldValue(named, e, site.field)
		return site, value, ok
	}
	return valueSite{}, nil, false
}

func fieldValue(named *types.Named, lit *ast.CompositeLit, field string) (ast.Expr, bool) {
	st, ok := named.Underlying().(*types.Struct)
	if !ok {
		return nil, false
	}
	for i, elt := range lit.Elts {
		if kv, ok := elt.(*ast.KeyValueExpr); ok {
			if key, ok := kv.Key.(*ast.Ident); ok && key.Name == field {
				return kv.Value, true
			}
			continue
		}
		if i < st.NumFields() && st.Field(i).Name() == field {
			return elt, true
		}
	}
	return nil, false
}

type valueKind int

const (
	valueComputed valueKind = iota
	valueConstant
	valueElsewhere
	valueForwarded
)

type resolved struct {
	kind  valueKind
	value string
}

func resolveValue(pass *analysis.Pass, m *project.Model, e ast.Expr, stack []ast.Node, site valueSite, returns map[string]string) resolved {
	if v, ok := constString(pass, e); ok {
		return resolved{valueConstant, v}
	}
	if call, ok := ast.Unparen(e).(*ast.CallExpr); ok && len(call.Args) == 0 {
		fn := typeutil.StaticCallee(pass.TypesInfo, call)
		if fn == nil || fn.Pkg() == nil {
			return resolved{}
		}
		if v, ok := returns[fn.FullName()]; ok {
			return resolved{valueConstant, v}
		}
		if fn.Pkg() != pass.Pkg && m.Role(fn.Pkg().Path()).Area != project.AreaExternal {
			return resolved{valueElsewhere, fn.FullName()}
		}
		return resolved{}
	}
	if id, ok := ast.Unparen(e).(*ast.Ident); ok && site.symbol(m).Path == pass.Pkg.Path() && isParam(pass, id, stack) {
		return resolved{kind: valueForwarded}
	}
	return resolved{}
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

func registryGlobal(row registryRow) *Global {
	return &Global{Run: func(m *project.Model, facts []any) []Finding {
		return uniqueValues(m, row, facts)
	}}
}

func uniqueValues(m *project.Model, row registryRow, facts []any) []Finding {
	returns := map[string]string{}
	var all []registration
	seen := map[token.Position]bool{}
	for _, f := range facts {
		rf, ok := f.(*registryFacts)
		if !ok {
			continue
		}
		for k, v := range rf.Returns {
			returns[k] = v
		}
		for _, r := range rf.Values {
			if !seen[r.Position] {
				seen[r.Position] = true
				all = append(all, r)
			}
		}
	}
	var out []Finding
	byValue := map[string][]registration{}
	for _, r := range all {
		if r.Callee != "" {
			v, ok := returns[r.Callee]
			if !ok {
				out = append(out, Finding{Position: r.Position, Message: Message(fmt.Sprintf("%s passes a computed %s to %s", r.Rel, row.what, r.Site), row.constant)})
				continue
			}
			r.Value = v
			if g, bad := checkFormat(row, r); bad {
				out = append(out, Finding{Position: r.Position, Message: Message(fmt.Sprintf("%s registers %s %q with %s", r.Rel, row.what, r.Value, r.Site), g)})
			}
		}
		byValue[r.Value] = append(byValue[r.Value], r)
	}
	values := make([]string, 0, len(byValue))
	for v := range byValue {
		values = append(values, v)
	}
	sort.Strings(values)
	for _, v := range values {
		regs := byValue[v]
		if len(regs) < 2 {
			continue
		}
		for i, r := range regs {
			var others []string
			for j, o := range regs {
				if j != i {
					others = append(others, where(m, o.Position))
				}
			}
			out = append(out, Finding{Position: r.Position, Message: Message(
				fmt.Sprintf("%s registers %s %q, also registered at %s", r.Rel, row.what, v, strings.Join(others, ", ")), row.unique)})
		}
	}
	return out
}

func where(m *project.Model, p token.Position) string {
	rel, err := filepath.Rel(m.Root, p.Filename)
	if err != nil {
		rel = p.Filename
	}
	return fmt.Sprintf("%s:%d", filepath.ToSlash(rel), p.Line)
}
