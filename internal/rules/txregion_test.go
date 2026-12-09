package rules_test

import (
	"path/filepath"
	"testing"

	"github.com/go-jimu/jimu/internal/lint"
	"github.com/go-jimu/jimu/internal/rules"
)

func TestTransactionRegionsAreBuiltOncePerPackage(t *testing.T) {
	var regionRules []rules.Rule
	for _, r := range rules.All() {
		if r.Mechanism == rules.MechTx {
			regionRules = append(regionRules, r)
		}
	}
	if len(regionRules) < 2 {
		t.Fatalf("found %d transaction-region rules, want several sharing one analysis", len(regionRules))
	}
	dir, err := filepath.Abs("testdata/tx/no-nested-within")
	if err != nil {
		t.Fatal(err)
	}
	before := rules.RegionBuilds()
	res, err := lint.Run(t.Context(), lint.Config{Dir: dir, Patterns: []string{"./..."}, Rules: regionRules})
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if len(res.Diagnostics) == 0 {
		t.Fatal("the transaction rules reported nothing on a fixture with nested transactions")
	}
	if got := rules.RegionBuilds() - before; got != 2 {
		t.Errorf("%d transaction rules built regions %d times over 2 packages, want once per package", len(regionRules), got)
	}
}
