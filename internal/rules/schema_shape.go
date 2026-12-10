package rules

import (
	"fmt"
	"strings"

	"github.com/go-jimu/jimu/internal/project"
)

var prohibitedTypesAndDDL = Rule{
	ID:        "schema/prohibited-types-and-ddl",
	Kind:      KindStyle,
	Checks:    "MySQL schemas use exact types and plain tables: the keyword precheck flags `FLOAT`, `DOUBLE`, `ENUM`, `SET`, `TIMESTAMP`, `DATETIME`, `FOREIGN KEY`, `TRIGGER`, `PROCEDURE`, `FUNCTION`, `VIEW`, `EVENT`, the last five in the patches too, where a table's comparison with `schema.sql` leaves them unseen; column types are confirmed by the integration test",
	Severity:  SeverityError,
	Mechanism: MechArtifact,
	Cost:      CostArtifacts,
	When:      []project.Capability{project.CapMySQL},
	Scope:     ScopeGlobal,
	Global:    artifactGlobal(checkProhibitedTypesAndDDL),
}

var columnsByTableRole = Rule{
	ID:        "schema/columns-by-table-role",
	Kind:      KindDesign,
	Checks:    "each table carries the columns of its role, named by `-- Role:`: `aggregate` (the default when the line is absent) `id`, `version`, `created_at`, `updated_at` and optional `deleted_at`; `append-only` `id` and `created_at`; `child` (an aggregate's child entities, saved with its root) and `projection` any columns",
	Severity:  SeverityError,
	Mechanism: MechArtifact,
	Cost:      CostArtifacts,
	When:      []project.Capability{project.CapSchema},
	Scope:     ScopeGlobal,
	Global:    artifactGlobal(checkColumnsByTableRole),
}

var replacements = map[string]string{
	"float":     "decimal(p,s), or bigint in minor units",
	"double":    "decimal(p,s), or bigint in minor units",
	"real":      "decimal(p,s), or bigint in minor units",
	"enum":      "tinyint with the states as Go constants, or varchar",
	"set":       "a child table, or varchar holding a JSON array",
	"timestamp": "bigint Unix milliseconds",
	"datetime":  "bigint Unix milliseconds, or date for a calendar day",
}

var prohibitedObjects = map[string]bool{"TRIGGER": true, "PROCEDURE": true, "FUNCTION": true, "VIEW": true, "EVENT": true}

func checkProhibitedTypesAndDDL(m *project.Model) []Finding {
	typeGuide := "Columns use exact, portable types, such as decimal or bigint minor units for amounts, tinyint or varchar for states, and bigint epoch milliseconds or date for time"
	var out []Finding
	for _, s := range m.Artifacts.Schemas {
		if s.Dialect() != project.MySQL {
			continue
		}
		for _, t := range s.Tables {
			for _, c := range t.Columns {
				if repl, ok := replacements[c.Type]; ok {
					out = append(out, tableFinding(m, s, c.Line, t.Name, fmt.Sprintf("column %s.%s is %s", t.Name, c.Name, strings.ToUpper(c.Type)),
						Guidance{Design: typeGuide, Change: fmt.Sprintf("Make %s.%s %s, in schema.sql and a patch", t.Name, c.Name, repl)}))
				}
			}
			for _, line := range t.ForeignKeys {
				out = append(out, tableFinding(m, s, line, t.Name, fmt.Sprintf("table %s declares a foreign key", t.Name), Guidance{
					Design: "Tables refer to each other by ID columns whose integrity the owning context keeps in code",
					Change: "Drop the FOREIGN KEY or REFERENCES clause and keep the ID column",
				}))
			}
		}
		out = append(out, prohibitedObjectFindings(m, s.Path, s.Statements)...)
		for _, p := range m.Artifacts.Patches {
			if p.Database == s.Database {
				out = append(out, prohibitedObjectFindings(m, p.Path, p.Statements)...)
			}
		}
	}
	return out
}

func prohibitedObjectFindings(m *project.Model, path string, statements []project.Statement) []Finding {
	var out []Finding
	for _, st := range statements {
		if prohibitedObjects[st.Kind] {
			out = append(out, fileFinding(m, path, st.Line, fmt.Sprintf("%s has CREATE %s", path, st.Kind), Guidance{
				Design: "Schemas hold tables and their indexes, and behaviour lives in Go use cases and projection tables",
				Change: fmt.Sprintf("Move the work of the %s into a use case or an event handler that writes a projection table", st.Kind),
			}))
		}
	}
	return out
}

var roleColumns = map[string][]string{
	"":            {"id", "version", "created_at", "updated_at"},
	"aggregate":   {"id", "version", "created_at", "updated_at"},
	"append-only": {"id", "created_at"},
	"child":       nil,
	"projection":  nil,
}

const tableRolePrinciple = "each table stores an aggregate, an aggregate's child entities, an append-only log or a projection, and its columns follow that role"

const markRole = "mark its role above CREATE TABLE: -- Role: child for an aggregate's child entities saved with the root, -- Role: append-only for rows only inserted, -- Role: projection for a read model"

func checkColumnsByTableRole(m *project.Model) []Finding {
	var out []Finding
	for _, s := range m.Artifacts.Schemas {
		for _, t := range businessTables(s) {
			required, known := roleColumns[t.Role]
			if !known {
				out = append(out, tableFinding(m, s, t.Line, t.Name, fmt.Sprintf("table %s declares -- Role: %s", t.Name, t.Role), Guidance{
					Design:    "The table names a role outside the ones that decide its columns, so its shape goes unchecked",
					Principle: tableRolePrinciple,
					Change:    "Write -- Role: child, append-only or projection, or delete the line for an aggregate table",
				}))
				continue
			}
			if len(t.Columns) == 0 {
				continue
			}
			var missing []string
			for _, c := range required {
				if _, ok := t.Column(c); !ok {
					missing = append(missing, c)
				}
			}
			if len(missing) == 0 {
				continue
			}
			out = append(out, tableFinding(m, s, t.Line, t.Name, fmt.Sprintf("%s table %s lacks %s", roleName(t.Role), t.Name, joinWords(missing)), roleGuide(t, missing)))
		}
	}
	return out
}

func roleName(role string) string {
	if role == "" {
		return "aggregate"
	}
	return role
}

func roleGuide(t project.Table, missing []string) Guidance {
	if t.Role == "append-only" {
		return Guidance{
			Design:    "The append-only table lacks the identity or insert time each of its rows records",
			Principle: tableRolePrinciple,
			Change:    fmt.Sprintf("%s, or %s", addColumns(t, missing), markRole),
		}
	}
	return Guidance{
		Design:    "The table stores an aggregate without its full identity, version and timestamps, or it holds rows of another role left unmarked",
		Principle: tableRolePrinciple,
		Change:    fmt.Sprintf("%s when it stores an aggregate, or %s", addColumns(t, missing), markRole),
	}
}

// addColumns words the change that gives t its missing columns: a primary key under another name becomes id, since a second key column would identify the row twice.
func addColumns(t project.Table, missing []string) string {
	key := primaryKey(t)
	if len(key) == 0 || missing[0] != "id" {
		return fmt.Sprintf("Add %s to %s", joinWords(missing), t.Name)
	}
	change := fmt.Sprintf("Rename the primary key column %s of %s to id, in expand-contract steps", key[0], t.Name)
	if len(key) > 1 {
		change = fmt.Sprintf("Make id the primary key of %s and keep %s as a unique key", t.Name, joinWords(key))
	}
	if len(missing) > 1 {
		change += fmt.Sprintf(", and add %s", joinWords(missing[1:]))
	}
	return change
}

func primaryKey(t project.Table) []string {
	for _, i := range t.Indexes {
		if i.Kind == project.IndexPrimary {
			return i.Columns
		}
	}
	return nil
}
