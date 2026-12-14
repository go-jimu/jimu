package rules

import (
	"fmt"
	"sort"
	"strings"

	"github.com/go-jimu/jimu/internal/project"
)

var tableOwnerExclusive = Rule{
	ID:        "schema/table-owner-exclusive",
	Kind:      KindDesign,
	Checks:    "`TableName()`, by which xorm finds a Data Object's table, maps only tables the context owns",
	Severity:  SeverityError,
	Mechanism: MechArtifact,
	Cost:      CostArtifacts,
	When:      []project.Capability{project.CapSchema},
	Also:      []project.Capability{project.CapXorm},
	Scope:     ScopeGlobal,
	Global:    joinGlobal(persistenceAnalyzer, checkTableOwnerExclusive),
}

var sqlCrossOwner = Rule{
	ID:        "schema/sql-cross-owner",
	Kind:      KindDesign,
	Checks:    "constant SQL and `go-sqlbuilder` table calls in a context or an `internal/pkg/runtime` package name only tables that owner owns (heuristic: the table after `FROM`, `JOIN`, `INTO` or `UPDATE` in a constant string that starts a statement, or the table argument to a `go-sqlbuilder` table method); test support packages are free",
	Severity:  SeverityError,
	Mechanism: MechArtifact,
	Cost:      CostTypes,
	When:      []project.Capability{project.CapSchema},
	Scope:     ScopeGlobal,
	Global:    joinGlobal(persistenceAnalyzer, checkSQLCrossOwner),
}

var doDDLAndCapabilitySync = Rule{
	ID:        "schema/do-ddl-and-capability-sync",
	Kind:      KindContract,
	GoDoc:     GoDoc{Package: "./internal/pkg/runtime/database"},
	Checks:    "the columns of a Data Object that xorm maps with `TableName()` match the owning table, a column named as xorm reads the tag: the quoted name, else a bare word other than xorm's keywords and SQL types, else the field's name; on every database, each contrib store the service uses has its table",
	Severity:  SeverityError,
	Mechanism: MechArtifact,
	Cost:      CostArtifacts,
	When:      []project.Capability{project.CapSchema},
	Scope:     ScopeGlobal,
	Global:    joinGlobal(persistenceAnalyzer, checkDODDLAndCapabilitySync),
}

type schemaTable struct {
	schema project.Schema
	table  project.Table
}

func tablesByName(m *project.Model) map[string]schemaTable {
	out := map[string]schemaTable{}
	for _, s := range m.Artifacts.Schemas {
		for _, t := range s.Tables {
			if _, dup := out[t.Name]; !dup {
				out[t.Name] = schemaTable{s, t}
			}
		}
	}
	return out
}

func persistence(facts []any) []*persistenceFacts {
	var out []*persistenceFacts
	for _, f := range facts {
		if p, ok := f.(*persistenceFacts); ok && p != nil {
			out = append(out, p)
		}
	}
	return out
}

func mapper(m *project.Model, pkg string) string {
	role := m.Role(pkg)
	switch role.Area {
	case project.AreaBusiness:
		return role.Context
	case project.AreaRuntime:
		first, _, _ := strings.Cut(role.Sub, "/")
		return first
	}
	return ""
}

func checkTableOwnerExclusive(m *project.Model, facts []any) []Finding {
	tables := tablesByName(m)
	var out []Finding
	for _, p := range persistence(facts) {
		owner := mapper(m, p.Pkg)
		if owner == "" {
			continue
		}
		for _, mp := range p.Mappings {
			st, ok := tables[mp.Table]
			if !ok || st.table.Owner == "" || st.table.Owner == owner {
				continue
			}
			out = append(out, Finding{Position: mp.Pos, Table: mp.Table, Message: Message(
				fmt.Sprintf("%s.TableName in %s maps table %s, whose -- Owner: is %s", mp.Type, owner, mp.Table, st.table.Owner),
				ownedGuide(owner, mp.Table, st.table.Owner))})
		}
	}
	return out
}

func checkSQLCrossOwner(m *project.Model, facts []any) []Finding {
	tables := tablesByName(m)
	var out []Finding
	for _, p := range persistence(facts) {
		owner := mapper(m, p.Pkg)
		if owner == "" || project.IsTestSupport(p.Pkg) {
			continue
		}
		for _, ref := range p.SQL {
			st, ok := tables[ref.Table]
			if !ok || st.table.Owner == "" || st.table.Owner == owner {
				continue
			}
			out = append(out, Finding{Position: ref.Pos, Table: ref.Table, Message: Message(
				fmt.Sprintf("constant SQL in %s names table %s, whose -- Owner: is %s", owner, ref.Table, st.table.Owner),
				sqlOwnedGuide(m, p.Pkg, owner, ref.Table, st.table.Owner))})
		}
	}
	return out
}

func ownedGuide(ctx, table, owner string) Guidance {
	return Guidance{
		Design:    "This context reads or writes another context's table, so the two share a persistence model across their boundary",
		Principle: "a context reads and writes the tables it owns and reaches other data through the owner's published contract",
		Change:    fmt.Sprintf("Read %s through %s's contract or a Port adapter in %s, or move the -- Owner: of %s to %s when %s alone maps it", table, owner, ctx, table, ctx, ctx),
	}
}

func sqlOwnedGuide(m *project.Model, pkg, owner, table, tableOwner string) Guidance {
	if m.Role(pkg).Area == project.AreaBusiness {
		return ownedGuide(owner, table, tableOwner)
	}
	return Guidance{
		Design:    "This runtime package reads or writes a table another owner maps, so it reaches past that owner's module into its persistence model",
		Principle: "a table is read and written by its owner alone, and runtime reaches a context only through what the context's module registers",
		Change:    fmt.Sprintf("Have %s do the work on %s and register it with its module, or move the -- Owner: of %s to %s when %s alone maps it", tableOwner, table, table, owner, owner),
	}
}

func checkDODDLAndCapabilitySync(m *project.Model, facts []any) []Finding {
	tables := tablesByName(m)
	var out []Finding
	for _, p := range persistence(facts) {
		for _, mp := range p.Mappings {
			cols, isDO := p.DOs[mp.Type]
			if !isDO {
				continue
			}
			st, ok := tables[mp.Table]
			if !ok {
				out = append(out, Finding{Position: mp.Pos, Table: mp.Table, Message: Message(
					fmt.Sprintf("%s maps table %s, which no schema.sql creates", mp.Type, mp.Table), doGuide(
						fmt.Sprintf("Create %s in migrations/<db>/schema.sql with a patch, or return the existing table's name from TableName", mp.Table)))})
				continue
			}
			for _, c := range cols {
				if _, ok := st.table.Column(c.Name); !ok {
					out = append(out, Finding{Position: c.Pos, Table: mp.Table, Message: Message(
						fmt.Sprintf("%s maps column %s, which table %s lacks", mp.Type, c.Name, mp.Table), doGuide(
							fmt.Sprintf("Add %s to %s in schema.sql and a patch, or remove the field from %s", c.Name, mp.Table, mp.Type)))})
				}
			}
		}
	}
	return append(out, storeFindings(m)...)
}

func doGuide(change string) Guidance {
	return Guidance{Design: "The data object and schema.sql describe different tables, so its inserts and reads fail against the migrated database", Change: change}
}

func storeFindings(m *project.Model) []Finding {
	var out []Finding
	for _, store := range project.Stores() {
		if !m.Uses(store.Symbol) {
			continue
		}
		guide := Guidance{
			Design: "The store's table in schema.sql differs from what its Schema() defines, so the store fails its first write against the migrated database",
			Change: fmt.Sprintf("Copy the columns of %s's Schema() into the CREATE TABLE of %s, with the -- Owner: of the internal/pkg/runtime package that builds the store", store.Symbol, store.Table),
		}
		st, ok := storeSchemaTable(m, store)
		switch {
		case !ok:
			file := "go.mod"
			if len(m.Artifacts.Schemas) > 0 {
				file = m.Artifacts.Schemas[0].Path
			}
			out = append(out, Finding{Position: m.Position(file, 1), Table: store.Table, Message: Message(
				fmt.Sprintf("the service uses %s and no schema.sql creates %s", store.Symbol, store.Table), guide)})
		case !sameColumns(st.table, store.Columns):
			out = append(out, tableFinding(m, st.schema, st.table.Line, st.table.Name,
				fmt.Sprintf("table %s differs from %s: %s", st.table.Name, store.Symbol, columnDiff(st.table, store.Columns)), guide))
		}
	}
	return out
}

func storeSchemaTable(m *project.Model, store project.Store) (schemaTable, bool) {
	for _, s := range m.Artifacts.Schemas {
		for _, t := range s.Tables {
			if t.Name == store.Table || sameColumns(t, store.Columns) {
				return schemaTable{s, t}, true
			}
		}
	}
	return schemaTable{}, false
}

func columnDiff(t project.Table, want []string) string {
	wanted := map[string]bool{}
	var missing, extra []string
	for _, c := range want {
		wanted[c] = true
		if _, ok := t.Column(c); !ok {
			missing = append(missing, c)
		}
	}
	for _, c := range t.Columns {
		if !wanted[c.Name] {
			extra = append(extra, c.Name)
		}
	}
	sort.Strings(extra)
	var parts []string
	if len(missing) > 0 {
		parts = append(parts, "missing "+joinWords(missing))
	}
	if len(extra) > 0 {
		parts = append(parts, "extra "+joinWords(extra))
	}
	return strings.Join(parts, ", ")
}
