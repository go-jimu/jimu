package rules

import (
	"go/ast"
	"go/token"
	"go/types"
	"reflect"
	"regexp"
	"strings"

	"golang.org/x/tools/go/analysis"

	"github.com/go-jimu/jimu/internal/project"
)

var plainColumn = regexp.MustCompile(`^[a-z][a-z0-9_]*$`)

var infraTagKeys = []string{"xorm", "db", "gorm", "sql", "yaml", "toml", "protobuf"}

func inDomain(s Source) bool { return inLayer(project.LayerDomain)(s) }

var eventJSONTags = Rule{
	ID:        "outbox/event-json-tags",
	Kind:      KindContract,
	GoDoc:     GoDoc{Package: project.ComponentsModule + "/event/outbox"},
	Checks:    "exported fields of domain types implementing `event.Event`, and of their payload types (the struct types of the same domain package that their JSON-encoded fields reach through pointers, slices, arrays, maps, named and generic types and nested structs; a type with its own `MarshalJSON` or `MarshalText` shapes its JSON and ends the walk), carry explicit snake_case `json` tags",
	Severity:  SeverityError,
	Mechanism: MechTag,
	Cost:      CostTypes,
	Scope:     ScopePackage,
	Analyzer: tagPolicy("outbox/event-json-tags", "Stored and published events keep a stable JSON shape.", []tagRow{
		{
			where: inDomain,
			owner: func(pass *analysis.Pass, spec *ast.TypeSpec) bool {
				role := eventPayloadRole(pass, spec)
				return role != "" && role != marshalledPayload
			},
			wholeType: func(pass *analysis.Pass, s Source, spec *ast.TypeSpec, fields []tagField) []tagFinding {
				role := eventPayloadRole(pass, spec)
				var out []tagFinding
				for _, f := range fields {
					if !f.Exported || f.Embedded || f.JSONSkipped {
						continue
					}
					name, ok := jsonName(f.Tag)
					if ok && (name == "-" || plainColumn.MatchString(name)) {
						continue
					}
					out = append(out, tagFinding{
						Pos:   f.pos(),
						Found: s.Rel + " " + role + " " + f.Type.Name.Name + "." + f.Name + " " + jsonTagState(f.Tag),
						Guidance: Guidance{
							Design: "The JSON key follows the Go field name, so renaming the field breaks decoding of stored outbox records and published payloads",
							Change: `Tag the field json:"` + toSnake(f.Name[strings.LastIndex(f.Name, ".")+1:]) + `"`,
						},
					})
				}
				return out
			},
		},
	}),
}

var noInfraTagsInDomain = Rule{
	ID:        "ddd/no-infra-tags-in-domain",
	Kind:      KindDesign,
	Checks:    "domain structs carry domain tags such as `validate`; persistence, config and wire tags (`xorm`, `db`, `gorm`, `sql`, `yaml`, `toml`, `protobuf`) live on infrastructure and contract types; `json` tags mark Domain Events and their payload types (as `outbox/event-json-tags` defines them), and the types such a walk reaches through a type with its own `MarshalJSON` or `MarshalText`, whose tags may shape what it writes",
	Severity:  SeverityError,
	Mechanism: MechTag,
	Cost:      CostTypes,
	Scope:     ScopePackage,
	Analyzer: func(m *project.Model) *analysis.Analyzer {
		return tagPolicy("ddd/no-infra-tags-in-domain", "Domain types are free of persistence and wire formats.", infraTagRows(m.Recognises(project.ComponentsModule)))(m)
	},
}

// infraTagRows is the policy of ddd/no-infra-tags-in-domain; events tells whether the model can tell a Domain Event from another domain type, and without it the json clause stays inactive.
func infraTagRows(events bool) []tagRow {
	return []tagRow{
		{
			where: inDomain,
			wholeType: func(pass *analysis.Pass, s Source, spec *ast.TypeSpec, fields []tagField) []tagFinding {
				payload := !events || eventPayloadRole(pass, spec) != ""
				var out []tagFinding
				for _, f := range fields {
					for _, key := range infraTagKeys {
						if _, ok := f.Tag.Lookup(key); ok {
							out = append(out, infraTagFinding(s, f, key, "Map the field in an infrastructure DO (do.go) and translate it in convert.go"))
						}
					}
					if _, ok := f.Tag.Lookup("json"); ok && !payload {
						out = append(out, infraTagFinding(s, f, "json", "Give the JSON shape to the DTO or contract that serialises it"))
					}
				}
				return out
			},
		},
	}
}

const marshalledPayload = "marshalled event payload"

// eventPayloadRole names spec "event" when it implements event.Event, "event payload" when an event's fields reach it within the package, "marshalled event payload" when they reach it only at or beyond a type with its own MarshalJSON or MarshalText, and "" otherwise.
func eventPayloadRole(pass *analysis.Pass, spec *ast.TypeSpec) string {
	obj, ok := pass.TypesInfo.Defs[spec.Name].(*types.TypeName)
	if !ok {
		return ""
	}
	return eventPayloads(pass)[obj]
}

func eventPayloads(pass *analysis.Pass) map[*types.TypeName]string {
	out := map[*types.TypeName]string{}
	sym, _ := project.LookupSymbol("event.Event")
	iface, ok := lookupInterface(pass.Pkg, sym)
	if !ok {
		return out
	}
	var events []*types.TypeName
	scope := pass.Pkg.Scope()
	for _, name := range scope.Names() {
		tn, ok := scope.Lookup(name).(*types.TypeName)
		if ok && !tn.IsAlias() && !types.IsInterface(tn.Type()) && (types.Implements(tn.Type(), iface) || types.Implements(types.NewPointer(tn.Type()), iface)) {
			out[tn] = "event"
			events = append(events, tn)
		}
	}
	declared := declaredFrom(pass)
	seen := map[string]bool{}
	var reach func(t types.Type, marshalled bool)
	var named func(u *types.Named, marshalled bool)
	named = func(u *types.Named, marshalled bool) {
		obj := u.Origin().Obj()
		key := types.TypeString(u, nil)
		if marshalled {
			key += " " + marshalledPayload
		}
		if seen[key] || out[obj] == "event" || obj.Pkg() != pass.Pkg {
			return
		}
		seen[key] = true
		if _, ok := u.Underlying().(*types.Struct); ok && (!marshalled || out[obj] == "") {
			out[obj] = "event payload"
			if marshalled {
				out[obj] = marshalledPayload
			}
		}
		reach(u.Underlying(), marshalled)
		if from, ok := declared[obj]; ok {
			named(from, marshalled)
		}
	}
	reach = func(t types.Type, marshalled bool) {
		switch u := types.Unalias(t).(type) {
		case *types.Pointer:
			reach(u.Elem(), marshalled)
		case *types.Slice:
			reach(u.Elem(), marshalled)
		case *types.Array:
			reach(u.Elem(), marshalled)
		case *types.Map:
			reach(u.Elem(), marshalled)
		case *types.Struct:
			for i := range u.NumFields() {
				if f := u.Field(i); jsonEncodes(f, reflect.StructTag(u.Tag(i))) {
					reach(f.Type(), marshalled)
				}
			}
		case *types.Named:
			named(u, marshalled || marshalsItself(u))
		}
	}
	for _, tn := range events {
		reach(tn.Type().Underlying(), false)
		if from, ok := declared[tn]; ok {
			named(from, false)
		}
	}
	return out
}

// declaredFrom maps each type of the package declared as `type A B` to the named type B, which declares the fields A has and passes it no methods.
func declaredFrom(pass *analysis.Pass) map[*types.TypeName]*types.Named {
	out := map[*types.TypeName]*types.Named{}
	for _, file := range pass.Files {
		for _, decl := range file.Decls {
			gen, ok := decl.(*ast.GenDecl)
			if !ok {
				continue
			}
			for _, spec := range gen.Specs {
				ts, ok := spec.(*ast.TypeSpec)
				if !ok || ts.Assign.IsValid() {
					continue
				}
				tn, ok := pass.TypesInfo.Defs[ts.Name].(*types.TypeName)
				if !ok {
					continue
				}
				if from, ok := types.Unalias(pass.TypesInfo.TypeOf(ts.Type)).(*types.Named); ok {
					out[tn] = from
				}
			}
		}
	}
	return out
}

// jsonEncodes reports whether encoding/json writes field f, tagged tag, into the enclosing object.
func jsonEncodes(f *types.Var, tag reflect.StructTag) bool {
	return (f.Exported() || f.Embedded()) && tag.Get("json") != "-"
}

// marshalsItself reports whether t or *t implements json.Marshaler or encoding.TextMarshaler, so its methods rather than its fields shape its JSON.
func marshalsItself(t types.Type) bool {
	for _, name := range []string{"MarshalJSON", "MarshalText"} {
		if obj, _, _ := types.LookupFieldOrMethod(types.NewPointer(t), true, nil, name); obj != nil {
			if _, ok := obj.(*types.Func); ok {
				return true
			}
		}
	}
	return false
}

func infraTagFinding(s Source, f tagField, key, change string) tagFinding {
	return tagFinding{
		Pos:   f.pos(),
		Found: s.Rel + " field " + f.Type.Name.Name + "." + f.Name + " has a " + key + " tag",
		Guidance: Guidance{
			Design:    "The domain type carries a persistence, configuration or wire format, so the model that format belongs to is missing",
			Principle: "domain types describe the business, each external format has its own model at the boundary, and json tags mark Domain Events and their payload types",
			Change:    change,
		},
	}
}

var validateTagsInDomainOrTransport = Rule{
	ID:        "ddd/validate-tags-in-domain-or-transport",
	Kind:      KindDesign,
	Checks:    "in `internal/business`, `validate:\"...\"` tags state business invariants on domain types and wire checks on transport types; application and infrastructure types carry plain fields",
	Severity:  SeverityError,
	Mechanism: MechTag,
	Cost:      CostSyntax,
	Scope:     ScopePackage,
	Analyzer: tagPolicy("ddd/validate-tags-in-domain-or-transport", "Business invariants live on domain types and wire checks on transport types.", []tagRow{
		{
			where: func(s Source) bool {
				return inArea(project.AreaBusiness)(s) && !inDomain(s) && !inLayer(project.LayerTransport)(s)
			},
			field: func(s Source, f tagField) []tagFinding {
				if _, ok := f.Tag.Lookup("validate"); !ok {
					return nil
				}
				return []tagFinding{{
					Pos:   f.pos(),
					Found: s.Rel + " field " + f.Type.Name.Name + "." + f.Name + " has a validate tag",
					Guidance: Guidance{
						Design:    "A constraint sits on an application or infrastructure type, so the domain value or transport request that owns it lacks it",
						Principle: "the domain owns business invariants, checked once by the domain factory, and transport owns wire-format checks",
						Change:    "State a business rule on the domain field and let the use case build the domain value; state a wire-format check on the transport request type",
					},
				}}
			},
		},
	}),
}

const doPrinciple = "infrastructure owns the persistence model and translates it to the domain"

var doHasTableName = Rule{
	ID:        "xorm/do-has-table-name",
	Kind:      KindDesign,
	Checks:    "structs xorm reads and writes as table rows (`Insert`, `Update`, `Get` by key) live in infrastructure or `internal/pkg/runtime` and implement `TableName() string`; query result shapes are free of it",
	Severity:  SeverityError,
	Mechanism: MechTag,
	Cost:      CostTypes,
	When:      []project.Capability{project.CapXorm},
	Scope:     ScopePackage,
	Analyzer:  customRule("xorm/do-has-table-name", "Table rows sit in infrastructure and name their table.", checkTableRows),
}

var rowWrites = map[string]bool{"Insert": true, "Update": true, "Delete": true}

func checkTableRows(pass *analysis.Pass, m *project.Model, _ project.Role) {
	if pass.TypesInfo == nil {
		return
	}
	reported := map[*types.TypeName]bool{}
	for _, f := range productionFiles(pass) {
		ast.Inspect(f, func(n ast.Node) bool {
			call, ok := n.(*ast.CallExpr)
			if !ok {
				return true
			}
			fn, ok := calleeOf(pass.TypesInfo, call).(*types.Func)
			if !ok || fn.Pkg() == nil || fn.Pkg().Path() != "xorm.io/xorm" || !rowWrites[fn.Name()] && (fn.Name() != "Get" || !byKey(pass.TypesInfo, call)) {
				return true
			}
			for _, arg := range call.Args {
				n := namedTypeOf(elemType(pass.TypesInfo.TypeOf(arg)))
				if n == nil || reported[n.Obj()] {
					continue
				}
				if _, isStruct := n.Underlying().(*types.Struct); !isStruct {
					continue
				}
				reported[n.Obj()] = true
				pos := arg.Pos()
				if n.Obj().Pkg() == pass.Pkg {
					pos = n.Obj().Pos()
				}
				tableRowFindings(pass, m, pos, n, fn.Name())
			}
			return true
		})
	}
}

func byKey(info *types.Info, call *ast.CallExpr) bool {
	sel, ok := ast.Unparen(call.Fun).(*ast.SelectorExpr)
	for ok {
		inner, isCall := ast.Unparen(sel.X).(*ast.CallExpr)
		if !isCall {
			return false
		}
		if fn, isFunc := calleeOf(info, inner).(*types.Func); isFunc && fn.Name() == "ID" {
			return true
		}
		sel, ok = ast.Unparen(inner.Fun).(*ast.SelectorExpr)
	}
	return false
}

func tableRowFindings(pass *analysis.Pass, m *project.Model, pos token.Pos, n *types.Named, verb string) {
	name := typeName(n)
	r := m.Role(n.Obj().Pkg().Path())
	if r.Layer != project.LayerInfrastructure && r.Area != project.AreaRuntime {
		reportAt(pass, pos, "xorm "+verb+" takes "+name+", a table row declared outside infrastructure", Guidance{
			Design:    "A persistence model sits outside the adapter that maps it, so storage leaks into the layer that holds it",
			Principle: doPrinciple,
			Change:    "Declare the row type in the infrastructure package of the repository that maps it and translate it to domain types there",
		})
	}
	if !hasStringMethod(n, "TableName") {
		reportAt(pass, pos, "table row "+name+" lacks a TableName method", Guidance{
			Design:    "The table row leaves its table to xorm's naming, so the mapping to the owning context's schema is implicit",
			Principle: doPrinciple,
			Change:    "Add func (" + n.Obj().Name() + ") TableName() string returning its table from schema.sql",
		})
	}
}

func jsonName(tag reflect.StructTag) (string, bool) {
	v, ok := tag.Lookup("json")
	if !ok {
		return "", false
	}
	name, _, _ := strings.Cut(v, ",")
	return name, name != ""
}

func jsonTagState(tag reflect.StructTag) string {
	if v, ok := tag.Lookup("json"); ok {
		return `has json tag "` + v + `"`
	}
	return "has an implicit json name"
}

var snapshotJSONTags = Rule{
	ID:        "idempotency/snapshot-json-tags",
	Kind:      KindContract,
	GoDoc:     GoDoc{Package: project.ComponentsModule + "/idempotency", Symbol: "DoWithin"},
	Checks:    "exported fields of `DoWithin[Res]`/`Do[Res]` results carry explicit `json` tags",
	Severity:  SeverityError,
	Mechanism: MechTag,
	Cost:      CostTypes,
	When:      []project.Capability{project.CapIdempotency},
	Scope:     ScopePackage,
	Analyzer: symbolPolicy("idempotency/snapshot-json-tags", "Replayed idempotent results keep a stable JSON shape.", []symbolRow{
		{
			match: known("idempotency.Do", "idempotency.DoWithin"),
			where: anywhere,
			check: snapshotFindings,
		},
	}),
}

func snapshotFindings(pass *analysis.Pass, s Source, u symbolUse) []symbolFinding {
	id, ok := u.Expr.(*ast.Ident)
	if sel, isSel := u.Expr.(*ast.SelectorExpr); isSel {
		id, ok = sel.Sel, true
	}
	inst, found := pass.TypesInfo.Instances[id]
	if !ok || !found || u.Call == nil || inst.TypeArgs.Len() == 0 {
		return nil
	}
	res := inst.TypeArgs.At(0)
	missing := untaggedFields(res, map[types.Type]bool{})
	if len(missing) == 0 {
		return nil
	}
	return []symbolFinding{{
		Pos:   u.Call.Pos(),
		Found: s.Rel + " stores " + types.TypeString(res, types.RelativeTo(pass.Pkg)) + " from " + u.Name + ", whose fields " + strings.Join(missing, ", ") + " lack json tags",
		Guidance: Guidance{
			Design: "The stored snapshot's keys follow the Go field names, so after a field rename a replay decodes an incomplete result",
			Change: "Tag each exported field of the result type with its snake_case json name",
		},
	}}
}

func untaggedFields(t types.Type, seen map[types.Type]bool) []string {
	t = types.Unalias(t)
	if seen[t] {
		return nil
	}
	seen[t] = true
	switch u := t.(type) {
	case *types.Pointer:
		return untaggedFields(u.Elem(), seen)
	case *types.Slice:
		return untaggedFields(u.Elem(), seen)
	case *types.Array:
		return untaggedFields(u.Elem(), seen)
	case *types.Map:
		return untaggedFields(u.Elem(), seen)
	case *types.Named:
		st, ok := u.Underlying().(*types.Struct)
		if !ok || u.Obj().Pkg() == nil || !strings.Contains(strings.Split(u.Obj().Pkg().Path(), "/")[0], ".") {
			return nil
		}
		return structUntagged(u.Obj().Name(), st, seen)
	case *types.Struct:
		return structUntagged("struct", u, seen)
	}
	return nil
}

func structUntagged(owner string, st *types.Struct, seen map[types.Type]bool) []string {
	var out []string
	for i := range st.NumFields() {
		f := st.Field(i)
		if !f.Exported() {
			continue
		}
		if _, ok := reflect.StructTag(st.Tag(i)).Lookup("json"); !ok && !f.Embedded() {
			out = append(out, owner+"."+f.Name())
		}
		if f.Pkg() != nil && f.Type() != nil {
			out = append(out, untaggedFields(f.Type(), seen)...)
		}
	}
	return out
}
