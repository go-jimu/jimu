package lint_test

import (
	"errors"
	"go/ast"
	"go/token"
	"os"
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
	Aliases:   []string{"fake/old-func"},
	Severity:  rules.SeverityError,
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

func TestRulesReportTheSeverityTheyDeclare(t *testing.T) {
	res := run(t, []string{"./..."}, "", nil)
	for _, d := range res.Diagnostics {
		want := rules.SeverityError
		if d.Rule == "fake/package-count" {
			want = rules.SeverityWarning
		}
		if d.Severity != want {
			t.Errorf("%s reports %s, want %s", d.Rule, d.Severity, want)
		}
	}
}

func TestExemptionsAcceptADeprecatedRuleIDWithANotice(t *testing.T) {
	res := run(t, []string{"./..."}, "alias.json", nil)
	if slices.Contains(keys(res), "fake/legacy-func internal/business/order/domain/order.go") || res.Applied != 1 {
		t.Errorf("diagnostics %q, applied %d: want the entry naming fake/old-func to absorb fake/legacy-func", keys(res), res.Applied)
	}
	if !slices.ContainsFunc(res.Warnings, func(w string) bool {
		return strings.Contains(w, "fake/old-func") && strings.Contains(w, "fake/legacy-func")
	}) {
		t.Errorf("warnings = %q, want a notice pointing fake/old-func to fake/legacy-func", res.Warnings)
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
	t.Setenv("CI", "")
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

func TestAnExpiredExemptionWithUnknownChangesIsAnEnvironmentErrorInCI(t *testing.T) {
	t.Setenv("CI", "true")
	dir, _ := filepath.Abs("testdata/svc")
	file, _ := filepath.Abs("testdata/exemptions/expired.json")
	_, err := lint.Run(t.Context(), lint.Config{Dir: dir, Patterns: []string{"./..."}, Rules: rules.InGroup("arch"), ExemptionFile: file, Base: "origin/main"})
	if err == nil || !strings.Contains(err.Error(), "expired on 2020-01-31") || !strings.Contains(err.Error(), "fetch-depth: 0") {
		t.Fatalf("Run error = %v, want an environment error naming the expired entry and fetch-depth: 0", err)
	}
	if res, err := lint.Run(t.Context(), lint.Config{Dir: dir, Patterns: []string{"./..."}, Rules: rules.InGroup("arch"), ExemptionFile: file, Changes: &lint.Changes{}}); err != nil || len(res.Problems) != 1 {
		t.Errorf("Run with known changes = %v, %v; want the expired entry reported as a warning", res, err)
	}
}

func TestArtifactRuleRunsWithoutFactsAndKeepsHeuristicFindingsWarnings(t *testing.T) {
	heuristic := rules.Rule{
		ID:        "fake/heuristic",
		Severity:  rules.SeverityError,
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

var legacyRegistry = rules.Rule{
	ID:        "fake/legacy-registry",
	Severity:  rules.SeverityWarning,
	Mechanism: rules.MechRegistry,
	Cost:      rules.CostSyntax,
	Scope:     rules.ScopeGlobal,
	Analyzer: func(m *project.Model) *analysis.Analyzer {
		a := legacyFunc.Analyzer(m)
		return &analysis.Analyzer{Name: "legacyregistry", Doc: "Reports Legacy functions and records the package.", Run: func(pass *analysis.Pass) (any, error) {
			if _, err := a.Run(pass); err != nil {
				return nil, err
			}
			return pass.Pkg.Path(), nil
		}}
	},
	Global: &rules.Global{
		Run: func(m *project.Model, facts []any) []rules.Finding {
			var paths []string
			for _, f := range facts {
				if p, ok := f.(string); ok && strings.Contains(p, "/domain") {
					paths = append(paths, p)
				}
			}
			return []rules.Finding{{Position: positionIn(m.Root, "go.sum"), Message: strings.Join(paths, ",")}}
		},
	},
}

func runOnly(t *testing.T, r rules.Rule, patterns ...string) *lint.Result {
	t.Helper()
	dir, err := filepath.Abs("testdata/svc")
	if err != nil {
		t.Fatal(err)
	}
	res, err := lint.Run(t.Context(), lint.Config{Dir: dir, Patterns: patterns, Registry: []rules.Rule{r}})
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	return res
}

func TestGlobalRuleWithAnAnalyzerReadsItsResultsAsFacts(t *testing.T) {
	res := runOnly(t, legacyRegistry, "./...")
	want := []string{
		"fake/legacy-registry go.sum",
		"fake/legacy-registry internal/business/billing/domain/billing.go",
		"fake/legacy-registry internal/business/order/domain/order.go",
	}
	if got := keys(res); !slices.Equal(got, want) {
		t.Fatalf("diagnostics =\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
	for _, d := range res.Diagnostics {
		if d.File == "go.sum" && d.Message != "example.com/svc/internal/business/billing/domain,example.com/svc/internal/business/order/domain" {
			t.Errorf("global phase saw facts %q, want both domain packages in package order", d.Message)
		}
	}
}

var legacyRename = rules.Rule{
	ID:        "fake/legacy-rename",
	Severity:  rules.SeverityError,
	Mechanism: rules.MechCustom,
	Cost:      rules.CostSyntax,
	Scope:     rules.ScopePackage,
	Analyzer: func(*project.Model) *analysis.Analyzer {
		return &analysis.Analyzer{Name: "legacyrename", Doc: "Offers an unsafe rename of Legacy functions.", Run: func(pass *analysis.Pass) (any, error) {
			for _, f := range pass.Files {
				for _, d := range f.Decls {
					if fd, ok := d.(*ast.FuncDecl); ok && strings.HasPrefix(fd.Name.Name, "Legacy") {
						pass.Report(analysis.Diagnostic{Pos: fd.Name.Pos(), Message: "found " + fd.Name.Name, SuggestedFixes: []analysis.SuggestedFix{{
							Message:   "rename",
							TextEdits: []analysis.TextEdit{{Pos: fd.Name.Pos(), End: fd.Name.End(), NewText: []byte("Current")}},
						}}})
					}
				}
			}
			return nil, nil
		}}
	},
}

func TestFixAppliesOnlySafeFixesAndRelints(t *testing.T) {
	stub, err := filepath.Abs("../testdata/stubs/uuid")
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	source := "package domain\n\nimport \"github.com/google/uuid\"\n\n// NewID returns a new ID.\nfunc NewID() string { return uuid.NewString() }\n\n// LegacyID returns a new ID.\nfunc LegacyID() uuid.UUID { return uuid.New() }\n"
	writeFiles(t, dir, map[string]string{
		"go.mod": "module example.com/fix\n\ngo 1.26.0\n\nrequire github.com/google/uuid v0.0.0\n\nreplace github.com/google/uuid => " + stub + "\n",
		"internal/business/order/domain/order.go": source,
	})
	uuidRule, _ := rules.Lookup("ddd/uuid-v7-only")
	res, err := lint.Run(t.Context(), lint.Config{Dir: dir, Patterns: []string{"./..."}, Registry: []rules.Rule{uuidRule, legacyRename}, Fix: true})
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if res.Fixed != 2 {
		t.Errorf("Fixed = %d, want the 2 uuid calls", res.Fixed)
	}
	if got := keys(res); !slices.Equal(got, []string{"fake/legacy-rename internal/business/order/domain/order.go"}) {
		t.Errorf("diagnostics after fixing = %q, want only the rule whose fix is not marked safe", got)
	}
	data, err := os.ReadFile(filepath.Join(dir, "internal/business/order/domain/order.go"))
	if err != nil {
		t.Fatal(err)
	}
	want := strings.NewReplacer("uuid.NewString()", "uuid.Must(uuid.NewV7()).String()", "uuid.New()", "uuid.Must(uuid.NewV7())").Replace(source)
	if string(data) != want {
		t.Errorf("fixed file =\n%s\nwant\n%s", data, want)
	}
}

func writeFiles(t *testing.T, dir string, files map[string]string) {
	t.Helper()
	for name, content := range files {
		path := filepath.Join(dir, name)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

func TestPartialRunKeepsThePackagePartOfAGlobalRule(t *testing.T) {
	res := runOnly(t, legacyRegistry, "./internal/business/order/...")
	want := []string{"fake/legacy-registry internal/business/order/domain/order.go"}
	if got := keys(res); !slices.Equal(got, want) {
		t.Errorf("diagnostics =\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
}

func TestDuplicateRegisteredValuesAreReportedAtBothSitesOnFullRunsOnly(t *testing.T) {
	dir, err := filepath.Abs("../rules/testdata/idempotency/scope-unique")
	if err != nil {
		t.Fatal(err)
	}
	scope, _ := rules.Lookup("idempotency/scope-unique")
	lintAt := func(patterns ...string) []string {
		res, err := lint.Run(t.Context(), lint.Config{Dir: dir, Patterns: patterns, Registry: []rules.Rule{scope}})
		if err != nil {
			t.Fatalf("Run: %v", err)
		}
		var duplicates []string
		for _, d := range res.Diagnostics {
			if strings.Contains(d.Message, "also registered at") {
				duplicates = append(duplicates, d.File)
			}
		}
		slices.Sort(duplicates)
		return duplicates
	}
	want := []string{
		"internal/business/billing/application/application.go",
		"internal/business/order/application/application.go",
	}
	if got := lintAt("./..."); !slices.Equal(got, want) {
		t.Errorf("full run reports duplicates at %q, want both sites %q", got, want)
	}
	if got := lintAt("./internal/..."); len(got) != 0 {
		t.Errorf("partial run reports duplicates at %q, want none", got)
	}
}
