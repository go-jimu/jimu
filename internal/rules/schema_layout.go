package rules

import (
	"fmt"

	"github.com/go-jimu/jimu/internal/project"
)

var layoutAndOwner = Rule{
	ID:        "schema/layout-and-owner",
	Checks:    "every `CREATE TABLE` in `migrations/<db>/schema.sql` has a valid `-- Owner:`; patches carry `Intent`, `Compatibility`, `Reversal`",
	Severity:  SeverityError,
	Stage:     StageExperimental,
	Mechanism: MechArtifact,
	Cost:      CostArtifacts,
	When:      []project.Capability{project.CapSchema},
	Scope:     ScopeGlobal,
	Global:    artifactGlobal(checkLayoutAndOwner),
}

var (
	ownerGuide = Guidance{
		Target: "Every table names the one bounded context or internal/pkg package that maps it",
		Change: "write `-- Owner: <name>` in the comment block above CREATE TABLE, with the context under internal/business or the package under internal/pkg that maps the table",
	}
	patchGuide = Guidance{
		Target: "Each change appended to a patch opens with `-- Intent:`, `-- Compatibility:` and `-- Reversal:` comment lines",
		Change: "put the three header lines above the statements of the change",
	}
	sqlTextGuide = Guidance{
		Target: "Schema and patch files are complete SQL text",
		Change: "close the quote or comment that the reported line opens",
	}
)

func checkLayoutAndOwner(m *project.Model) []Finding {
	var out []Finding
	for _, s := range m.Artifacts.Schemas {
		if s.Err != nil {
			out = append(out, parseErrorFinding(m, s.Path, s.Err, sqlTextGuide))
		}
		for _, t := range s.Tables {
			switch {
			case t.OwnerLine == 0:
				out = append(out, tableFinding(m, s, t.Line, t.Name, fmt.Sprintf("table %s in %s has no -- Owner: line", t.Name, s.Path), ownerGuide))
			case t.Owner == "":
				out = append(out, tableFinding(m, s, t.Line, t.Name, fmt.Sprintf("table %s has an empty -- Owner: line", t.Name), ownerGuide))
			case !isOwner(m, t.Owner):
				out = append(out, tableFinding(m, s, t.Line, t.Name, fmt.Sprintf("table %s names owner %s, which is neither a bounded context nor an internal/pkg package", t.Name, t.Owner), ownerGuide))
			}
		}
	}
	for _, p := range m.Artifacts.Patches {
		if p.Err != nil {
			out = append(out, parseErrorFinding(m, p.Path, p.Err, sqlTextGuide))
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
