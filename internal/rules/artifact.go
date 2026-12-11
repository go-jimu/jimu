package rules

import (
	"fmt"
	"slices"
	"strings"

	"golang.org/x/tools/go/analysis"

	"github.com/go-jimu/jimu/internal/project"
)

func artifactGlobal(run func(m *project.Model) []Finding) *Global {
	return &Global{Run: func(m *project.Model, _ []any) []Finding { return run(m) }}
}

func joinGlobal(facts *analysis.Analyzer, run func(m *project.Model, facts []any) []Finding) *Global {
	return &Global{Facts: func(*project.Model) *analysis.Analyzer { return facts }, Run: run}
}

func tableFinding(m *project.Model, s project.Schema, line int, table, found string, g Guidance) Finding {
	return Finding{Position: m.Position(s.Path, line), Message: Message(found, g), Table: table}
}

func fileFinding(m *project.Model, file string, line int, found string, g Guidance) Finding {
	return Finding{Position: m.Position(file, line), Message: Message(found, g)}
}

func parseErrorFinding(m *project.Model, file string, err error, g Guidance) Finding {
	return fileFinding(m, file, 1, fmt.Sprintf("%s stops parsing: %v", file, err), g)
}

func isOwner(m *project.Model, owner string) bool {
	return slices.Contains(m.Contexts(), owner) || slices.Contains(m.RuntimePackages(), owner)
}

func storeTable(t project.Table) (project.Store, bool) {
	for _, s := range project.Stores() {
		if t.Name == s.Table || sameColumns(t, s.Columns) {
			return s, true
		}
	}
	return project.Store{}, false
}

func sameColumns(t project.Table, columns []string) bool {
	if len(t.Columns) != len(columns) {
		return false
	}
	for _, c := range columns {
		if _, ok := t.Column(c); !ok {
			return false
		}
	}
	return true
}

func businessTables(s project.Schema) []project.Table {
	var out []project.Table
	for _, t := range s.Tables {
		if _, store := storeTable(t); !store {
			out = append(out, t)
		}
	}
	return out
}

func joinWords(words []string) string {
	switch len(words) {
	case 0:
		return ""
	case 1:
		return words[0]
	}
	return strings.Join(words[:len(words)-1], ", ") + " and " + words[len(words)-1]
}
