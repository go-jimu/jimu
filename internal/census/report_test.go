package main

import (
	"strings"
	"testing"
)

func TestCompareMatchesAFindingByRuleFileAndLine(t *testing.T) {
	t.Parallel()
	base := []Finding{
		{Rule: "tx/a", File: "a.go", Line: 3, Message: "old words."},
		{Rule: "tx/a", File: "b.go", Line: 9, Message: "fixed by the change."},
	}
	head := []Finding{
		{Rule: "tx/a", File: "a.go", Line: 3, Message: "new words."},
		{Rule: "arch/b", File: "c.go", Line: 1, Message: "a new rule reports this. More."},
	}
	diffs := Compare(base, head)
	if len(diffs) != 2 || diffs[0].Rule != "arch/b" || diffs[1].Rule != "tx/a" {
		t.Fatalf("Compare returned %+v, want arch/b then tx/a", diffs)
	}
	if d := diffs[0]; d.Base != 0 || d.Head != 1 || len(d.Appeared) != 1 || len(d.Gone) != 0 {
		t.Errorf("arch/b = %+v, want one finding that appeared", d)
	}
	if d := diffs[1]; d.Base != 2 || d.Head != 1 || len(d.Appeared) != 0 || len(d.Gone) != 1 || d.Gone[0].File != "b.go" {
		t.Errorf("tx/a = %+v, want the reworded finding kept and b.go gone", d)
	}
}

func TestRenderReportsChangesExemptionsAndAFailedRun(t *testing.T) {
	t.Parallel()
	var out strings.Builder
	Render(&out, "v0.4.2", []Service{
		{
			Name:       "shop",
			Base:       Run{Findings: []Finding{{Rule: "tx/a", File: "b.go", Line: 9, Message: "Gone now. More."}}},
			Head:       Run{Findings: []Finding{{Rule: "arch/b", File: "c.go", Line: 1, Message: "New here. More."}}, Problems: []string{"`tx/a` at `b.go`: matches nothing"}},
			Exemptions: []Exemption{{Rule: "tx/a", Scope: "b.go", Reason: "a clock read waits on nothing"}},
		},
		{Name: "broken", Head: Run{Err: "exit status 2\npackages failed to load"}},
	})
	for _, want := range []string{
		"# Census: v0.4.2 against the working tree",
		"| `arch/b` | 0 | 1 | 0 | 1 |",
		"| `tx/a` | 1 | 0 | 1 | 0 |",
		"### Appeared\n\n- `arch/b` c.go:1: New here.\n",
		"### Went\n\n- `tx/a` b.go:9: Gone now.\n",
		"- `tx/a` at `b.go`: a clock read waits on nothing",
		"### Exemption problems with the working tree\n\n- `tx/a` at `b.go`: matches nothing",
		"## broken\n\nThe working tree ran into an error:\n\n```text\nexit status 2\npackages failed to load",
	} {
		if !strings.Contains(out.String(), want) {
			t.Errorf("report lacks %q:\n%s", want, out.String())
		}
	}
}
