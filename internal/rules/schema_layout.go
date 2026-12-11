package rules

import (
	"fmt"

	"github.com/go-jimu/jimu/internal/project"
)

var tableOwner = Rule{
	ID:        "schema/table-owner",
	Kind:      KindDesign,
	Checks:    "every `CREATE TABLE` in `migrations/<db>/schema.sql` names one owning context or runtime package with `-- Owner:`",
	Severity:  SeverityError,
	Mechanism: MechArtifact,
	Cost:      CostArtifacts,
	When:      []project.Capability{project.CapSchema},
	Scope:     ScopeGlobal,
	Global:    artifactGlobal(checkTableOwner),
}

var databaseMatchesAdapter = Rule{
	ID:        "schema/database-matches-adapter",
	Kind:      KindContract,
	GoDoc:     GoDoc{Package: "./internal/pkg/runtime/database"},
	Checks:    "a service has one transactional database: its contrib transaction adapters (`transaction/xorm` and `transaction/mysql` on MySQL, `transaction/pgx` on PostgreSQL) run on one of MySQL and PostgreSQL, and `migrations/mysql/` or `migrations/postgresql/` is the directory of that one",
	Severity:  SeverityError,
	Mechanism: MechArtifact,
	Cost:      CostArtifacts,
	Scope:     ScopeGlobal,
	Global:    artifactGlobal(checkDatabaseMatchesAdapter),
}

func checkDatabaseMatchesAdapter(m *project.Model) []Finding {
	used := m.AdapterDatabases()
	if len(used) == 0 {
		return nil
	}
	if len(used) > 1 {
		return []Finding{fileFinding(m, "go.mod", 1, fmt.Sprintf("the service uses the transaction adapters of %s and %s", used[0].Title(), used[1].Title()), Guidance{
			Design: "A use case commits its Aggregates and the contrib stores in one local transaction, which one database alone gives, and rules, jimu add and the schema checks read that one",
			Change: "Keep the adapter of the database the service runs on and move the data of the other to a service of its own",
		})}
	}
	var out []Finding
	for _, s := range m.Artifacts.Schemas {
		if d := project.DialectOf(s.Database); d == "" || d == used[0] {
			continue
		}
		out = append(out, fileFinding(m, s.Path, 1, fmt.Sprintf("%s sits in migrations/%s, and the service runs on %s", s.Path, s.Database, used[0].Title()), Guidance{
			Design: fmt.Sprintf("Rules and jimu add read the schema of a %s service from migrations/%s, so this one is held to another database's conventions and new tables land beside it", used[0].Title(), used[0]),
			Change: fmt.Sprintf("Move the directory to migrations/%s", used[0]),
		}))
	}
	return out
}

var patchHeader = Rule{
	ID:        "schema/patch-header",
	Kind:      KindStyle,
	Checks:    "every patch in `migrations/<db>/patches/` starts with `Intent`, `Compatibility` and `Reversal` comments",
	Severity:  SeverityError,
	Mechanism: MechArtifact,
	Cost:      CostArtifacts,
	When:      []project.Capability{project.CapSchema},
	Scope:     ScopeGlobal,
	Global:    artifactGlobal(checkPatchHeader),
}

const schemaPrinciple = "each table belongs to the one context that maps it"

var (
	ownerGuide = Guidance{
		Design:    "The table lacks a known owner, so the context whose model it stores is unnamed",
		Principle: schemaPrinciple,
		Change:    "Write `-- Owner: <name>` in the comment block above CREATE TABLE, naming the context under internal/business or the package under internal/pkg/runtime that maps the table",
	}
	patchGuide = Guidance{
		Design: "Each go-jimu patch records its Intent, Compatibility and Reversal, so a reviewer sees which expand or contract step it takes and how to undo it",
		Change: "Open the segment with `-- Intent:`, `-- Compatibility:` and `-- Reversal:` lines above its statements",
	}
	schemaTextGuide = Guidance{
		Design:    "The file ends inside a quote or comment, so the tables and owners it declares are unreadable",
		Principle: schemaPrinciple,
		Change:    "Close the quote or comment that the reported line opens",
	}
	patchTextGuide = Guidance{
		Design: "A go-jimu patch is plain SQL with comment headers, so its segments and headers are readable",
		Change: "Close the quote or comment that the reported line opens",
	}
)

func checkTableOwner(m *project.Model) []Finding {
	var out []Finding
	for _, s := range m.Artifacts.Schemas {
		if s.Err != nil {
			out = append(out, parseErrorFinding(m, s.Path, s.Err, schemaTextGuide))
		}
		for _, t := range s.Tables {
			switch {
			case t.OwnerLine == 0:
				out = append(out, tableFinding(m, s, t.Line, t.Name, fmt.Sprintf("table %s in %s has no -- Owner: line", t.Name, s.Path), ownerGuide))
			case t.Owner == "":
				out = append(out, tableFinding(m, s, t.Line, t.Name, fmt.Sprintf("table %s has an empty -- Owner: line", t.Name), ownerGuide))
			case !isOwner(m, t.Owner):
				out = append(out, tableFinding(m, s, t.Line, t.Name, fmt.Sprintf("table %s names owner %s, which is neither a bounded context nor an internal/pkg/runtime package", t.Name, t.Owner), ownerGuide))
			}
		}
	}
	return out
}

func checkPatchHeader(m *project.Model) []Finding {
	var out []Finding
	for _, p := range m.Artifacts.Patches {
		if p.Err != nil {
			out = append(out, parseErrorFinding(m, p.Path, p.Err, patchTextGuide))
		}
		for _, seg := range p.Segments {
			if f, ok := checkSegment(m, p, seg); ok {
				out = append(out, f)
			}
		}
	}
	return out
}

func checkSegment(m *project.Model, p project.Patch, seg project.Segment) (Finding, bool) {
	if !seg.Intent {
		return fileFinding(m, p.Path, seg.Line, "patch statements start before an Intent header in "+p.Path, patchGuide), true
	}
	var missing []string
	if !seg.Compatibility {
		missing = append(missing, "Compatibility")
	}
	if !seg.Reversal {
		missing = append(missing, "Reversal")
	}
	if len(missing) == 0 {
		return Finding{}, false
	}
	return fileFinding(m, p.Path, seg.Line, fmt.Sprintf("patch segment lacks %s headers", joinWords(missing)), patchGuide), true
}
