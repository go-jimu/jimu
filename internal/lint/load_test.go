package lint_test

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"

	"golang.org/x/tools/go/analysis"

	"github.com/go-jimu/jimu/internal/lint"
	"github.com/go-jimu/jimu/internal/project"
	"github.com/go-jimu/jimu/internal/rules"
)

func writeModule(t *testing.T, dir string, files map[string]string) {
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

type recorder struct {
	mu    sync.Mutex
	seen  []string
	typed bool
}

func (r *recorder) record(pass *analysis.Pass) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.seen = append(r.seen, pass.Pkg.Path())
	r.typed = r.typed || pass.TypesInfo != nil
}

func (r *recorder) packages() []string {
	r.mu.Lock()
	defer r.mu.Unlock()
	out := slices.Clone(r.seen)
	slices.Sort(out)
	return out
}

func recordingRule(id string, cost rules.Cost, rec *recorder) rules.Rule {
	return rules.Rule{
		ID:        id,
		Severity:  rules.SeverityWarning,
		Stage:     rules.StageStable,
		Mechanism: rules.MechCustom,
		Cost:      cost,
		Scope:     rules.ScopePackage,
		Analyzer: func(*project.Model) *analysis.Analyzer {
			return &analysis.Analyzer{Name: strings.ReplaceAll(strings.ReplaceAll(id, "/", "_"), "-", "_"), Doc: "Records the packages it runs on.", RunDespiteErrors: true, Run: func(pass *analysis.Pass) (any, error) {
				rec.record(pass)
				return nil, nil
			}}
		},
	}
}

func runRules(t *testing.T, dir string, selected ...rules.Rule) *lint.Result {
	t.Helper()
	res, err := lint.Run(t.Context(), lint.Config{Dir: dir, Patterns: []string{"./..."}, Rules: selected, Registry: selected})
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	return res
}

const illTyped = "package domain\n\nvar Total int = \"forty-two\"\n"

func TestSyntaxCostRulesRunWithoutTypeChecking(t *testing.T) {
	dir := t.TempDir()
	writeModule(t, dir, map[string]string{
		"go.mod":                          "module example.com/svc\n\ngo 1.26.0\n",
		"internal/business/a/domain/a.go": illTyped,
	})
	rec := &recorder{}
	res := runRules(t, dir, recordingRule("fake/syntax", rules.CostSyntax, rec))
	if len(res.LoadErrors) != 0 {
		t.Errorf("a syntax-only run reported %q; it type-checks nothing, so a type error goes unseen", res.LoadErrors)
	}
	if rec.typed {
		t.Error("a syntax-only run handed the analyzer type information")
	}
	if got := rec.packages(); !slices.Equal(got, []string{"example.com/svc/internal/business/a/domain"}) {
		t.Errorf("analysed %q, want the one package", got)
	}
}

func TestATypesCostRuleTypeChecksEveryPackage(t *testing.T) {
	dir := t.TempDir()
	writeModule(t, dir, map[string]string{
		"go.mod":                          "module example.com/svc\n\ngo 1.26.0\n",
		"internal/business/a/domain/a.go": illTyped,
	})
	syntax, typed := &recorder{}, &recorder{}
	res := runRules(t, dir, recordingRule("fake/syntax", rules.CostSyntax, syntax), recordingRule("fake/types", rules.CostTypes, typed))
	if len(res.LoadErrors) == 0 || !strings.Contains(strings.Join(res.LoadErrors, "\n"), "forty-two") {
		t.Errorf("load errors = %q, want the type error", res.LoadErrors)
	}
	if !typed.typed || !syntax.typed {
		t.Error("with a types-cost rule selected, every analyzer gets type information")
	}
}
