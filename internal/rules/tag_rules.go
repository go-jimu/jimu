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

var quotedColumn = regexp.MustCompile(`^(-|'[a-z][a-z0-9_]*'( pk)?)$`)

var plainColumn = regexp.MustCompile(`^[a-z][a-z0-9_]*$`)

var xormTagWords = map[string]bool{
	"pk": true, "null": true, "notnull": true, "not": true, "autoincr": true, "unique": true, "index": true,
	"extends": true, "deleted": true, "created": true, "updated": true, "version": true, "default": true,
	"comment": true, "json": true, "jsonb": true, "cache": true, "nocache": true, "local": true, "utc": true,
	"unsigned": true, "bool": true, "int": true, "integer": true, "bigint": true, "smallint": true, "tinyint": true,
	"mediumint": true, "varchar": true, "char": true, "text": true, "mediumtext": true, "longtext": true,
	"blob": true, "mediumblob": true, "longblob": true, "bytea": true, "binary": true, "varbinary": true,
	"date": true, "datetime": true, "timestamp": true, "timestampz": true, "time": true, "decimal": true,
	"numeric": true, "float": true, "double": true, "real": true, "bit": true, "enum": true, "set": true,
	"uuid": true, "serial": true, "bigserial": true,
}

var infraTagKeys = []string{"xorm", "db", "gorm", "sql", "yaml", "toml", "protobuf"}

func inDomain(s Source) bool { return inLayer(project.LayerDomain)(s) }

var eventJSONTags = Rule{
	ID:        "outbox/event-json-tags",
	Kind:      KindContract,
	GoDoc:     GoDoc{Package: project.ComponentsModule + "/event", Symbol: "Event"},
	Checks:    "exported fields of domain types implementing `event.Event` carry explicit snake_case `json` tags",
	Severity:  SeverityError,
	Mechanism: MechTag,
	Cost:      CostTypes,
	Scope:     ScopePackage,
	Analyzer: tagPolicy("outbox/event-json-tags", "Stored and published events keep a stable JSON shape.", []tagRow{
		{
			where: inDomain,
			owner: implementsKnown("event.Event"),
			field: func(s Source, f tagField) []tagFinding {
				if !f.Exported || f.Embedded {
					return nil
				}
				name, ok := jsonName(f.Tag)
				if ok && (name == "-" || plainColumn.MatchString(name)) {
					return nil
				}
				return []tagFinding{{
					Pos:   f.pos(),
					Found: s.Rel + " event " + f.Type.Name.Name + "." + f.Name + " " + jsonTagState(f.Tag),
					Guidance: Guidance{
						Design: "Event fields carry explicit snake_case json tags, so renaming a Go field keeps stored outbox records and published payloads readable",
						Change: `Tag the field json:"` + toSnake(f.Name) + `"`,
					},
				}}
			},
		},
	}),
}

var noInfraTagsInDomain = Rule{
	ID:        "ddd/no-infra-tags-in-domain",
	Kind:      KindDesign,
	Checks:    "domain structs carry domain tags such as `validate`; persistence, config and wire tags (`xorm`, `db`, `gorm`, `sql`, `yaml`, `toml`, `protobuf`) live on infrastructure and contract types; `json` tags mark Domain Events",
	Severity:  SeverityError,
	Mechanism: MechTag,
	Cost:      CostTypes,
	Scope:     ScopePackage,
	Analyzer: tagPolicy("ddd/no-infra-tags-in-domain", "Domain types are free of persistence and wire formats.", []tagRow{
		{
			where: inDomain,
			wholeType: func(pass *analysis.Pass, s Source, spec *ast.TypeSpec, fields []tagField) []tagFinding {
				event := implementsKnown("event.Event")(pass, spec)
				var out []tagFinding
				for _, f := range fields {
					for _, key := range infraTagKeys {
						if _, ok := f.Tag.Lookup(key); ok {
							out = append(out, infraTagFinding(s, f, key, "Map the field in an infrastructure DO (do.go) and translate it in convert.go"))
						}
					}
					if _, ok := f.Tag.Lookup("json"); ok && !event {
						out = append(out, infraTagFinding(s, f, "json", "Give the JSON shape to the DTO or contract that serialises it"))
					}
				}
				return out
			},
		},
	}),
}

func infraTagFinding(s Source, f tagField, key, change string) tagFinding {
	return tagFinding{
		Pos:   f.pos(),
		Found: s.Rel + " field " + f.Type.Name.Name + "." + f.Name + " has a " + key + " tag",
		Guidance: Guidance{
			Design:    "The domain type carries a persistence, configuration or wire format, so the model that format belongs to is missing",
			Principle: "domain types describe the business, each external format has its own model at the boundary, and json tags mark Domain Events",
			Change:    change,
		},
	}
}

var noValidateTagsOutsideDomain = Rule{
	ID:        "ddd/no-validate-tags-outside-domain",
	Kind:      KindDesign,
	Checks:    "in `internal/business`, `validate:\"...\"` tags state business invariants on domain types; transport input states wire checks in its contract",
	Severity:  SeverityError,
	Mechanism: MechTag,
	Cost:      CostSyntax,
	Scope:     ScopePackage,
	Analyzer: tagPolicy("ddd/no-validate-tags-outside-domain", "Business invariants live on domain types.", []tagRow{
		{
			where: func(s Source) bool { return inArea(project.AreaBusiness)(s) && !inDomain(s) },
			field: func(s Source, f tagField) []tagFinding {
				if _, ok := f.Tag.Lookup("validate"); !ok {
					return nil
				}
				return []tagFinding{{
					Pos:   f.pos(),
					Found: s.Rel + " field " + f.Type.Name.Name + "." + f.Name + " has a validate tag",
					Guidance: Guidance{
						Design:    "A business invariant sits on a type outside the domain, so the domain value that owns it lacks it",
						Principle: "the domain owns business invariants, checked once by the domain factory",
						Change:    "State the constraint on the domain field and let the use case build the domain value",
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
	Checks:    "structs xorm reads and writes as table rows (`Insert`, `Update`, `Get` by key) live in infrastructure or `internal/pkg` and implement `TableName() string`; query result shapes are free of it",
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
			if !ok || fn.Pkg() == nil || fn.Pkg().Path() != "xorm.io/xorm" || !(rowWrites[fn.Name()] || fn.Name() == "Get" && byKey(pass.TypesInfo, call)) {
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
	if r.Layer != project.LayerInfrastructure && r.Area != project.AreaPkg {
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
			Design: "Idempotent results are stored as JSON snapshots with explicit json tags, so a replay after a field rename still decodes",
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
