package rules_test

import (
	"os"
	"regexp"
	"strings"
	"testing"

	"github.com/go-jimu/jimu/internal/rules"
)

type catalogRow struct {
	checks, severity, mechanism, cost, when, status string
}

func readCatalog(t *testing.T) map[string]catalogRow {
	t.Helper()
	data, err := os.ReadFile("../../docs/rules.md")
	if err != nil {
		t.Fatal(err)
	}
	rows := map[string]catalogRow{}
	for _, line := range strings.Split(string(data), "\n") {
		if !strings.HasPrefix(line, "| `") {
			continue
		}
		cells := strings.Split(strings.Trim(line, "|"), " | ")
		if len(cells) != 7 {
			continue
		}
		for i := range cells {
			cells[i] = strings.TrimSpace(cells[i])
		}
		id := strings.Trim(cells[0], "`")
		if _, dup := rows[id]; dup {
			t.Errorf("docs/rules.md lists %s twice", id)
		}
		rows[id] = catalogRow{cells[1], cells[2], cells[3], cells[4], cells[5], cells[6]}
	}
	return rows
}

func TestCatalogMatchesRegistry(t *testing.T) {
	catalog := readCatalog(t)
	registered := map[string]bool{}
	for _, r := range rules.All() {
		registered[r.ID] = true
		row, ok := catalog[r.ID]
		if !ok {
			t.Errorf("%s is registered but has no row in docs/rules.md", r.ID)
			continue
		}
		want := catalogRow{r.Checks, string(r.Severity), string(r.Mechanism), string(r.Cost), r.WhenText(), string(r.Stage)}
		if row != want {
			t.Errorf("docs/rules.md row for %s = %+v, registry says %+v", r.ID, row, want)
		}
	}
	for id, row := range catalog {
		if row.mechanism == "integration test" {
			continue
		}
		if row.status != "planned" && !registered[id] {
			t.Errorf("docs/rules.md marks %s %s, but no rule with that ID is registered", id, row.status)
		}
	}
}

func TestSelect(t *testing.T) {
	got, unknown := rules.Select("arch/*, test/no-prod-import-test-pkgs,nope/*")
	if len(got) != len(rules.InGroup("arch"))+1 {
		t.Errorf("Select picked %d rules, want every arch rule and one test rule", len(got))
	}
	if len(unknown) != 1 || unknown[0] != "nope/*" {
		t.Errorf("unknown = %q, want [nope/*]", unknown)
	}
}

var codeSpan = regexp.MustCompile("`[^`]*`")

func TestChecksStateTheTarget(t *testing.T) {
	for _, r := range rules.All() {
		if prose := codeSpan.ReplaceAllString(r.Checks, ""); negation.MatchString(prose) {
			t.Errorf("%s: Checks %q names what to avoid; state the target layout", r.ID, r.Checks)
		}
	}
}
