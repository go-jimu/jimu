package rules

import (
	"fmt"
	"regexp"
	"strings"

	"github.com/go-jimu/jimu/internal/project"
)

var namingAndComments = Rule{
	ID:          "schema/naming-and-comments",
	Checks:      "lower snake_case singular table names, `uniq_`/`idx_` indexes, comments on every table and column",
	Severity:    SeverityError,
	Stage:       StageExperimental,
	Mechanism:   MechArtifact,
	Cost:        CostArtifacts,
	When:        []project.Capability{project.CapSchema},
	Scope:       ScopeGlobal,
	Engineering: true,
	Global:      artifactGlobal(checkNamingAndComments),
}

var prohibitedTypesAndDDL = Rule{
	ID:          "schema/prohibited-types-and-ddl",
	Checks:      "MySQL schemas use exact types and plain tables: the keyword precheck flags `FLOAT`, `DOUBLE`, `ENUM`, `SET`, `TIMESTAMP`, `DATETIME`, `FOREIGN KEY`, `TRIGGER`, `PROCEDURE`, `FUNCTION`, `VIEW`, `EVENT`; column types are confirmed by the integration test",
	Severity:    SeverityError,
	Stage:       StageExperimental,
	Mechanism:   MechArtifact,
	Cost:        CostArtifacts,
	When:        []project.Capability{project.CapMySQL},
	Scope:       ScopeGlobal,
	Engineering: true,
	Global:      artifactGlobal(checkProhibitedTypesAndDDL),
}

var columnsByTableRole = Rule{
	ID:        "schema/columns-by-table-role",
	Checks:    "standard columns (`id`, `version`, `created_at`, `updated_at`, optional `deleted_at`) on aggregate tables; projections opt out with `-- Role: projection`",
	Severity:  SeverityError,
	Stage:     StageExperimental,
	Mechanism: MechArtifact,
	Cost:      CostArtifacts,
	When:      []project.Capability{project.CapSchema},
	Scope:     ScopeGlobal,
	Global:    artifactGlobal(checkColumnsByTableRole),
}

var (
	snakeCase      = regexp.MustCompile(`^[a-z][a-z0-9]*(_[a-z0-9]+)*$`)
	camelBoundary  = regexp.MustCompile(`([a-z0-9])([A-Z])`)
	tableNameGuide = func(change string) Guidance {
		return Guidance{Design: "Table names are lower snake_case and singular, such as `order_line`", Change: change}
	}
	indexGuide = func(change string) Guidance {
		return Guidance{Design: "Indexes are named `idx_<columns>`, unique ones `uniq_<columns>`", Change: change}
	}
	commentGuide = func(change string) Guidance {
		return Guidance{Design: "Every table and column carries a COMMENT that says what it holds", Change: change}
	}
)

func checkNamingAndComments(m *project.Model) []Finding {
	var out []Finding
	for _, s := range m.Artifacts.Schemas {
		for _, t := range businessTables(s) {
			out = append(out, tableNameFindings(m, s, t)...)
			for _, idx := range t.Indexes {
				if f, ok := indexNameFinding(m, s, t, idx); ok {
					out = append(out, f)
				}
			}
			if !t.Comment {
				out = append(out, tableFinding(m, s, t.Line, t.Name, fmt.Sprintf("table %s has no COMMENT", t.Name),
					commentGuide("Add COMMENT='<what a row is>' to the table options")))
			}
			for _, c := range t.Columns {
				if !c.Comment {
					out = append(out, tableFinding(m, s, c.Line, t.Name, fmt.Sprintf("column %s.%s has no COMMENT", t.Name, c.Name),
						commentGuide("Add COMMENT '<what it holds>' to the column definition")))
				}
			}
		}
	}
	return out
}

func tableNameFindings(m *project.Model, s project.Schema, t project.Table) []Finding {
	if !snakeCase.MatchString(t.Name) {
		want := strings.ToLower(camelBoundary.ReplaceAllString(t.Name, "${1}_${2}"))
		return []Finding{tableFinding(m, s, t.Line, t.Name, fmt.Sprintf("table %s is not lower snake_case", t.Name),
			tableNameGuide(fmt.Sprintf("Rename it to %s in schema.sql, a patch and the TableName of its DO", want)))}
	}
	words := strings.Split(t.Name, "_")
	last := words[len(words)-1]
	if strings.HasSuffix(last, "s") && !strings.HasSuffix(last, "ss") && !strings.HasSuffix(last, "us") && !strings.HasSuffix(last, "is") {
		words[len(words)-1] = strings.TrimSuffix(last, "s")
		return []Finding{tableFinding(m, s, t.Line, t.Name, fmt.Sprintf("table %s reads as plural", t.Name),
			tableNameGuide(fmt.Sprintf("Rename it to %s in schema.sql, a patch and the TableName of its DO", strings.Join(words, "_"))))}
	}
	return nil
}

func indexNameFinding(m *project.Model, s project.Schema, t project.Table, idx project.Index) (Finding, bool) {
	prefix := "idx_"
	switch idx.Kind {
	case project.IndexPrimary:
		return Finding{}, false
	case project.IndexUnique:
		prefix = "uniq_"
	}
	if strings.HasPrefix(idx.Name, prefix) {
		return Finding{}, false
	}
	want := prefix + strings.Join(idx.Columns, "_")
	found := fmt.Sprintf("index %s on %s is named without the %s prefix", idx.Name, t.Name, prefix)
	if idx.Name == "" {
		found = fmt.Sprintf("an index on %s has no name", t.Name)
	}
	return tableFinding(m, s, idx.Line, t.Name, found, indexGuide(fmt.Sprintf("Name it %s", want))), true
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
		if !s.MySQL() {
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
		for _, st := range s.Statements {
			if prohibitedObjects[st.Kind] {
				out = append(out, fileFinding(m, s.Path, st.Line, fmt.Sprintf("%s has CREATE %s", s.Path, st.Kind), Guidance{
					Design: "Schemas hold tables and their indexes, and behaviour lives in Go use cases and projection tables",
					Change: fmt.Sprintf("Move the work of the %s into a use case or an event handler that writes a projection table", st.Kind),
				}))
			}
		}
	}
	return out
}

var standardColumns = []string{"id", "version", "created_at", "updated_at"}

func checkColumnsByTableRole(m *project.Model) []Finding {
	var out []Finding
	for _, s := range m.Artifacts.Schemas {
		for _, t := range businessTables(s) {
			if t.Role == "projection" || len(t.Columns) == 0 {
				continue
			}
			var missing []string
			for _, c := range standardColumns {
				if _, ok := t.Column(c); !ok {
					missing = append(missing, c)
				}
			}
			if len(missing) == 0 {
				continue
			}
			out = append(out, tableFinding(m, s, t.Line, t.Name, fmt.Sprintf("aggregate table %s lacks %s", t.Name, joinWords(missing)), Guidance{
				Design:    "The table stores an aggregate without its full identity, version and timestamps, or it holds a read model left unmarked",
				Principle: "each table stores one aggregate or one projection, and its columns follow that role",
				Change:    fmt.Sprintf("Add %s to %s when it stores an aggregate, or mark it as a read model with -- Role: projection above CREATE TABLE", joinWords(missing), t.Name),
			}))
		}
	}
	return out
}
