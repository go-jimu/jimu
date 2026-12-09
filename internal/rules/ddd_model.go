package rules

import (
	"go/types"

	"github.com/go-jimu/jimu/internal/project"
)

func isAggregate(m *project.Model, t types.Type) bool {
	n := namedTypeOf(t)
	if n == nil || n.Obj().Pkg() == nil || m.Role(n.Obj().Pkg().Path()).Layer != project.LayerDomain {
		return false
	}
	st, ok := n.Underlying().(*types.Struct)
	if !ok {
		return false
	}
	for i := range st.NumFields() {
		ft := st.Field(i).Type()
		if isNamedSymbol(ft, "event.Events") || isNamedSymbol(ft, "event.Collection") {
			return true
		}
	}
	return false
}

func typeName(t types.Type) string {
	if n := namedTypeOf(t); n != nil && n.Obj().Pkg() != nil {
		return n.Obj().Pkg().Name() + "." + n.Obj().Name()
	}
	return types.TypeString(t, nil)
}
