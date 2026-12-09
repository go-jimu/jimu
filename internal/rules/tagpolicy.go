package rules

import (
	"go/ast"
	"go/token"
	"go/types"
	"reflect"
	"strconv"

	"golang.org/x/tools/go/analysis"

	"github.com/go-jimu/jimu/internal/project"
)

// tagField is one field of a struct type declared in the package under analysis.
type tagField struct {
	Type     *ast.TypeSpec
	Field    *ast.Field
	Name     string
	Tag      reflect.StructTag
	Exported bool
	Embedded bool
}

// tagFinding is a diagnostic a tag row derives from a struct type or one of its fields.
type tagFinding struct {
	Pos   token.Pos
	Found string
	Guidance
	Fixes []analysis.SuggestedFix
}

// tagRow is one row of the tag policy table: struct types in sources where, matching owner, are checked field by field or as a whole.
type tagRow struct {
	where     func(Source) bool
	tests     bool
	owner     func(*analysis.Pass, *ast.TypeSpec) bool
	field     func(Source, tagField) []tagFinding
	wholeType func(*analysis.Pass, Source, *ast.TypeSpec, []tagField) []tagFinding
}

func tagPolicy(id, doc string, rows []tagRow) func(*project.Model) *analysis.Analyzer {
	return func(m *project.Model) *analysis.Analyzer {
		return &analysis.Analyzer{
			Name:             analyzerName(id),
			Doc:              doc,
			RunDespiteErrors: true,
			Run: func(pass *analysis.Pass) (any, error) {
				runTagPolicy(pass, m, rows)
				return nil, nil
			},
		}
	}
}

func runTagPolicy(pass *analysis.Pass, m *project.Model, rows []tagRow) {
	for _, f := range moduleFiles(pass, m) {
		ast.Inspect(f.File, func(n ast.Node) bool {
			spec, ok := n.(*ast.TypeSpec)
			if !ok {
				return true
			}
			st, ok := spec.Type.(*ast.StructType)
			if !ok {
				return true
			}
			fields := structFields(spec, st)
			for _, r := range rows {
				if f.Test && !r.tests || !r.where(f.Source) || r.owner != nil && !r.owner(pass, spec) {
					continue
				}
				var found []tagFinding
				if r.wholeType != nil {
					found = append(found, r.wholeType(pass, f.Source, spec, fields)...)
				}
				for _, fd := range fields {
					if r.field != nil {
						found = append(found, r.field(f.Source, fd)...)
					}
				}
				for _, t := range found {
					pass.Report(analysis.Diagnostic{Pos: t.Pos, Message: Message(t.Found, t.Guidance), SuggestedFixes: t.Fixes})
				}
			}
			return true
		})
	}
}

func structFields(spec *ast.TypeSpec, st *ast.StructType) []tagField {
	var out []tagField
	for _, field := range st.Fields.List {
		var tag reflect.StructTag
		if field.Tag != nil {
			if raw, err := strconv.Unquote(field.Tag.Value); err == nil {
				tag = reflect.StructTag(raw)
			}
		}
		if len(field.Names) == 0 {
			out = append(out, tagField{Type: spec, Field: field, Name: embeddedName(field.Type), Tag: tag, Embedded: true, Exported: ast.IsExported(embeddedName(field.Type))})
			continue
		}
		for _, name := range field.Names {
			out = append(out, tagField{Type: spec, Field: field, Name: name.Name, Tag: tag, Exported: name.IsExported()})
		}
	}
	return out
}

func embeddedName(e ast.Expr) string {
	switch t := e.(type) {
	case *ast.StarExpr:
		return embeddedName(t.X)
	case *ast.SelectorExpr:
		return t.Sel.Name
	case *ast.Ident:
		return t.Name
	case *ast.IndexExpr:
		return embeddedName(t.X)
	case *ast.IndexListExpr:
		return embeddedName(t.X)
	}
	return ""
}

func (f tagField) pos() token.Pos {
	if f.Field.Tag != nil {
		return f.Field.Tag.Pos()
	}
	return f.Field.Pos()
}

func implementsKnown(name string) func(*analysis.Pass, *ast.TypeSpec) bool {
	sym, ok := project.LookupSymbol(name)
	if !ok {
		panic("rules: unknown symbol " + name + "; register it in internal/project/known.go")
	}
	return func(pass *analysis.Pass, spec *ast.TypeSpec) bool {
		obj, ok := pass.TypesInfo.Defs[spec.Name].(*types.TypeName)
		if !ok {
			return false
		}
		iface, ok := lookupInterface(pass.Pkg, sym)
		return ok && (types.Implements(obj.Type(), iface) || types.Implements(types.NewPointer(obj.Type()), iface))
	}
}

func lookupInterface(pkg *types.Package, sym project.Symbol) (*types.Interface, bool) {
	seen := map[*types.Package]bool{}
	var visit func(*types.Package) (*types.Interface, bool)
	visit = func(p *types.Package) (*types.Interface, bool) {
		if seen[p] {
			return nil, false
		}
		seen[p] = true
		if p.Path() == sym.Path {
			if obj := p.Scope().Lookup(sym.Name); obj != nil {
				iface, ok := obj.Type().Underlying().(*types.Interface)
				return iface, ok
			}
			return nil, false
		}
		for _, imp := range p.Imports() {
			if iface, ok := visit(imp); ok {
				return iface, true
			}
		}
		return nil, false
	}
	return visit(pkg)
}

func hasStringMethod(t types.Type, name string) bool {
	obj, _, _ := types.LookupFieldOrMethod(types.NewPointer(t), true, nil, name)
	fn, ok := obj.(*types.Func)
	if !ok {
		return false
	}
	sig := fn.Signature()
	if sig.Params().Len() != 0 || sig.Results().Len() != 1 {
		return false
	}
	b, ok := sig.Results().At(0).Type().(*types.Basic)
	return ok && b.Kind() == types.String
}
