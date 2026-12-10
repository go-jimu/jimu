package rules

import (
	"fmt"
	"strings"

	"github.com/go-jimu/jimu/internal/project"
)

var prohibitedTypesAndDDL = Rule{
	ID:        "schema/prohibited-types-and-ddl",
	Kind:      KindStyle,
	Checks:    "schemas use exact types and plain tables. The keyword precheck flags, on MySQL, `FLOAT`, `DOUBLE`, `REAL`, `ENUM`, `SET`, `TIMESTAMP` and `DATETIME`; on PostgreSQL, `REAL`, `DOUBLE PRECISION`, `FLOAT`, `MONEY`, `TIMESTAMP` without time zone, `TIME WITH TIME ZONE`, `CHAR`, `VARCHAR`, `SERIAL` and `CREATE TYPE`; on both, `FOREIGN KEY`, `TRIGGER`, `PROCEDURE`, `FUNCTION`, `VIEW` and `EVENT`, the last five and `CREATE TYPE` in the patches too, where a table's comparison with `schema.sql` leaves them unseen; column types are confirmed by the integration test",
	Severity:  SeverityError,
	Mechanism: MechArtifact,
	Cost:      CostArtifacts,
	When:      []project.Capability{project.CapMySQL, project.CapPostgreSQL},
	Also:      []project.Capability{project.CapSchema},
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

// vocabulary is the column types one database's schemas leave out, each with the type that takes its place.
type vocabulary struct {
	guide        string
	replacements map[string]string
}

const (
	mysqlNumber      = "decimal(p,s), or bigint in minor units"
	postgresqlNumber = "NUMERIC(p,s), or BIGINT in minor units"
	postgresqlText   = "TEXT with a CHECK on char_length"
	postgresqlKey    = "an integer column GENERATED ALWAYS AS IDENTITY"
)

var vocabularies = map[project.Database]vocabulary{
	project.MySQL: {
		guide: "Columns use exact, portable types, such as decimal or bigint minor units for amounts, tinyint or varchar for states, and bigint epoch milliseconds or date for time",
		replacements: map[string]string{
			"float":     mysqlNumber,
			"double":    mysqlNumber,
			"real":      mysqlNumber,
			"enum":      "tinyint with the states as Go constants, or varchar",
			"set":       "a child table, or varchar holding a JSON array",
			"timestamp": "bigint Unix milliseconds",
			"datetime":  "bigint Unix milliseconds, or date for a calendar day",
		},
	},
	project.PostgreSQL: {
		guide: "Columns hold NUMERIC or integers for numbers, a SMALLINT code or TEXT for a choice, TIMESTAMPTZ or DATE for time, UUID for a UUID, and TEXT with a CHECK on char_length for text",
		replacements: map[string]string{
			"float":       postgresqlNumber,
			"double":      postgresqlNumber,
			"real":        postgresqlNumber,
			"money":       postgresqlNumber,
			"timestamp":   "TIMESTAMPTZ",
			"timetz":      "TIMESTAMPTZ, or TIME for a time of day",
			"char":        postgresqlText,
			"varchar":     postgresqlText,
			"serial":      postgresqlKey,
			"serial4":     postgresqlKey,
			"serial8":     postgresqlKey,
			"bigserial":   postgresqlKey,
			"smallserial": postgresqlKey,
		},
	},
}

var prohibitedObjects = map[string]Guidance{
	"TRIGGER":   behaviourGuide("TRIGGER"),
	"PROCEDURE": behaviourGuide("PROCEDURE"),
	"FUNCTION":  behaviourGuide("FUNCTION"),
	"VIEW":      behaviourGuide("VIEW"),
	"EVENT":     behaviourGuide("EVENT"),
	"TYPE": {
		Design: "Columns use the database's own types, and a choice is a code or text that Go constants name",
		Change: "Drop the type and make its columns SMALLINT or TEXT",
	},
}

func behaviourGuide(kind string) Guidance {
	return Guidance{
		Design: "Schemas hold tables and their indexes, and behaviour lives in Go use cases and projection tables",
		Change: fmt.Sprintf("Move the work of the %s into a use case or an event handler that writes a projection table", kind),
	}
}

func checkProhibitedTypesAndDDL(m *project.Model) []Finding {
	var out []Finding
	for _, s := range m.Artifacts.Schemas {
		words, ok := vocabularies[s.Dialect()]
		if !ok {
			continue
		}
		for _, t := range s.Tables {
			for _, c := range t.Columns {
				if repl, ok := words.replacements[c.Type]; ok {
					out = append(out, tableFinding(m, s, c.Line, t.Name, fmt.Sprintf("column %s.%s is %s", t.Name, c.Name, strings.ToUpper(c.Type)),
						Guidance{Design: words.guide, Change: fmt.Sprintf("Make %s.%s %s, in schema.sql and a patch", t.Name, c.Name, repl)}))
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
		if guide, ok := prohibitedObjects[st.Kind]; ok {
			out = append(out, fileFinding(m, path, st.Line, fmt.Sprintf("%s has CREATE %s", path, st.Kind), guide))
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
