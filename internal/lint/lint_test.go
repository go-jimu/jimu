package lint_test

import (
	"errors"
	"go/ast"
	"go/token"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"golang.org/x/tools/go/analysis"

	"github.com/go-jimu/jimu/internal/lint"
	"github.com/go-jimu/jimu/internal/project"
	"github.com/go-jimu/jimu/internal/rules"
)

var legacyFunc = rules.Rule{
	ID:        "fake/legacy-func",
	Severity:  rules.SeverityError,
	Stage:     rules.StageStable,
	Mechanism: rules.MechCustom,
	Cost:      rules.CostSyntax,
	Scope:     rules.ScopePackage,
	Analyzer: func(*project.Model) *analysis.Analyzer {
		return &analysis.Analyzer{Name: "legacy", Doc: "Reports Legacy functions.", Run: func(pass *analysis.Pass) (any, error) {
			for _, f := range pass.Files {
				for _, d := range f.Decls {
					if fd, ok := d.(*ast.FuncDecl); ok && strings.HasPrefix(fd.Name.Name, "Legacy") {
						pass.Reportf(fd.Name.Pos(), "found %s", fd.Name.Name)
					}
				}
			}
			return nil, nil
		}}
	},
}

var packageCount = rules.Rule{
	ID:        "fake/package-count",
	Severity:  rules.SeverityWarning,
	Stage:     rules.StageStable,
	Mechanism: rules.MechRegistry,
	Cost:      rules.CostSyntax,
	Scope:     rules.ScopeGlobal,
	Global: &rules.Global{
		Facts: func(*project.Model) *analysis.Analyzer {
			return &analysis.Analyzer{Name: "pkgfact", Doc: "Records the package path.", Run: func(pass *analysis.Pass) (any, error) {
				return pass.Pkg.Path(), nil
			}}
		},
		Run: func(m *project.Model, _ []any) []rules.Finding {
			return []rules.Finding{{Position: positionIn(m.Root, "go.mod"), Message: "packages seen"}}
		},
	},
}

func positionIn(root, file string) token.Position {
	return token.Position{Filename: filepath.Join(root, file), Line: 1, Column: 1}
}

func run(t *testing.T, patterns []string, exemptions string, changes []string) *lint.Result {
	t.Helper()
	dir, err := filepath.Abs("testdata/svc")
	if err != nil {
		t.Fatal(err)
	}
	cfg := lint.Config{
		Dir:      dir,
		Patterns: patterns,
		Registry: append(rules.All(), legacyFunc, packageCount),
		Rules:    append(append(rules.InGroup("arch"), rules.InGroup("test")...), legacyFunc, packageCount),
		Now:      time.Date(2026, 12, 9, 0, 0, 0, 0, time.UTC),
	}
	if exemptions != "" {
		cfg.ExemptionFile, _ = filepath.Abs(filepath.Join("testdata/exemptions", exemptions))
	}
	if changes != nil {
		cfg.Changes = &lint.Changes{Files: changes}
	}
	res, err := lint.Run(t.Context(), cfg)
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	return res
}

func keys(res *lint.Result) []string {
	var out []string
	for _, d := range res.Diagnostics {
		out = append(out, d.Rule+" "+d.File)
	}
	slices.Sort(out)
	return out
}

func TestFullRunReportsEveryRuleIncludingGlobalOnes(t *testing.T) {
	res := run(t, []string{"./..."}, "", nil)
	if !res.Full {
		t.Fatal("./... from the module root is a full run")
	}
	want := []string{
		"arch/context-isolation internal/business/order/application/application.go",
		"arch/context-isolation internal/business/order/application/billing.go",
		"arch/domain-denylist internal/business/order/domain/audit.go",
		"arch/domain-denylist internal/business/order/domain/order.go",
		"fake/legacy-func internal/business/billing/domain/billing.go",
		"fake/legacy-func internal/business/order/domain/order.go",
		"fake/package-count go.mod",
	}
	if got := keys(res); !slices.Equal(got, want) {
		t.Errorf("diagnostics =\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
	if !res.Failed() {
		t.Error("a stable error diagnostic fails the run")
	}
}

func TestExperimentalRulesWarn(t *testing.T) {
	res := run(t, []string{"./..."}, "", nil)
	for _, d := range res.Diagnostics {
		if strings.HasPrefix(d.Rule, "arch/") && d.Severity != rules.SeverityWarning {
			t.Errorf("%s is experimental and reports %s, want warning", d.Rule, d.Severity)
		}
	}
}

func TestPartialRunSkipsGlobalRulesAndExemptionChecks(t *testing.T) {
	res := run(t, []string{"./internal/business/order/..."}, "stale.json", nil)
	if res.Full {
		t.Fatal("a subset of packages is a partial run")
	}
	for _, d := range res.Diagnostics {
		if d.Rule == "fake/package-count" {
			t.Error("partial run ran a global rule")
		}
	}
	if len(res.Problems) != 0 {
		t.Errorf("partial run checked exemptions: %+v", res.Problems)
	}
}

func TestUnknownBuildTagsWarn(t *testing.T) {
	res := run(t, []string{"./..."}, "", nil)
	if !slices.ContainsFunc(res.Warnings, func(w string) bool { return strings.Contains(w, "tooling") }) {
		t.Errorf("warnings = %q, want one naming the unknown tag tooling", res.Warnings)
	}
}

func TestExemptionsAbsorbDiagnosticsInScope(t *testing.T) {
	res := run(t, []string{"./..."}, "scope.json", nil)
	want := []string{
		"arch/domain-denylist internal/business/order/domain/audit.go",
		"fake/legacy-func internal/business/billing/domain/billing.go",
		"fake/package-count go.mod",
	}
	if got := keys(res); !slices.Equal(got, want) {
		t.Errorf("diagnostics =\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
	if res.Applied != 3 || len(res.Problems) != 0 {
		t.Errorf("applied %d with problems %+v, want 3 and none", res.Applied, res.Problems)
	}
}

func TestExemptionProblems(t *testing.T) {
	tests := []struct {
		name     string
		file     string
		changes  []string
		severity rules.Severity
		message  string
		kept     string
	}{
		{"count overflow fails and reports the hits", "overflow.json", nil, rules.SeverityError, "covers 2 diagnostics", "arch/context-isolation internal/business/order/application/billing.go"},
		{"stale entry fails", "stale.json", nil, rules.SeverityError, "matches no diagnostic", ""},
		{"expired entry fails a change touching its scope", "expired.json", []string{"internal/business/order/domain/order.go"}, rules.SeverityError, "expired on 2020-01-31", ""},
		{"expired entry warns other changes", "expired.json", []string{"README.md"}, rules.SeverityWarning, "expired on 2020-01-31", ""},
		{"expired entry warns when changes are unknown", "expired.json", nil, rules.SeverityWarning, "expired on 2020-01-31", ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			res := run(t, []string{"./..."}, tt.file, tt.changes)
			if len(res.Problems) != 1 {
				t.Fatalf("problems = %+v, want one", res.Problems)
			}
			p := res.Problems[0]
			if p.Severity != tt.severity || !strings.Contains(p.Message, tt.message) {
				t.Errorf("problem = %+v, want %s containing %q", p, tt.severity, tt.message)
			}
			if tt.kept != "" && !slices.Contains(keys(res), tt.kept) {
				t.Errorf("diagnostics %q, want %q kept", keys(res), tt.kept)
			}
		})
	}
}

func TestArtifactRuleRunsWithoutFactsAndKeepsHeuristicFindingsWarnings(t *testing.T) {
	heuristic := rules.Rule{
		ID:        "fake/heuristic",
		Severity:  rules.SeverityError,
		Stage:     rules.StageStable,
		Mechanism: rules.MechArtifact,
		Cost:      rules.CostArtifacts,
		Scope:     rules.ScopeGlobal,
		Global: &rules.Global{Run: func(m *project.Model, facts []any) []rules.Finding {
			if facts != nil {
				t.Errorf("a rule without Facts got facts %v", facts)
			}
			return []rules.Finding{
				{Position: positionIn(m.Root, "go.mod"), Message: "certain"},
				{Position: positionIn(m.Root, "go.mod"), Message: "guess", Severity: rules.SeverityWarning},
			}
		}},
	}
	dir, _ := filepath.Abs("testdata/svc")
	res, err := lint.Run(t.Context(), lint.Config{Dir: dir, Patterns: []string{"./..."}, Rules: []rules.Rule{heuristic}, Registry: append(rules.All(), heuristic)})
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]rules.Severity{}
	for _, d := range res.Diagnostics {
		got[d.Message] = d.Severity
	}
	if got["certain"] != rules.SeverityError || got["guess"] != rules.SeverityWarning {
		t.Errorf("severities = %v, want certain error and guess warning", got)
	}
}

func TestContractRulesRejectExemptions(t *testing.T) {
	dir, _ := filepath.Abs("testdata/svc")
	file, _ := filepath.Abs("testdata/exemptions/contract.json")
	_, err := lint.Run(t.Context(), lint.Config{Dir: dir, Patterns: []string{"./..."}, ExemptionFile: file})
	if err == nil || !strings.Contains(err.Error(), "contract/breaking takes no exemptions") {
		t.Fatalf("Run error = %v, want the contract/* entry rejected", err)
	}
	var invalid *lint.ExemptionError
	if !errors.As(err, &invalid) {
		t.Errorf("error %T is not an *lint.ExemptionError", err)
	}
}
