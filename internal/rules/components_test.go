package rules_test

import (
	"testing"

	"github.com/go-jimu/jimu/internal/lint"
	"github.com/go-jimu/jimu/internal/rules"
)

func TestComponentsBeforeV1LeavesTheComponentRulesInactive(t *testing.T) {
	var selected []rules.Rule
	for _, r := range rules.All() {
		if r.Mechanism != rules.MechNetwork {
			selected = append(selected, r)
		}
	}
	res, err := lint.Run(t.Context(), lint.Config{Dir: "testdata/health/components-v1", Patterns: []string{"./..."}, Rules: selected})
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, d := range res.Diagnostics {
		if d.Rule == "health/components-v1" {
			found = true
			continue
		}
		t.Errorf("%s reported %q below components v1; rules and clauses keyed on component package paths stay inactive", d.Rule, d.Message)
	}
	if !found {
		t.Error("health/components-v1 reported nothing on go.mod requiring components v0.12.14")
	}
}
