package rules_test

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"golang.org/x/tools/go/analysis/analysistest"

	"github.com/go-jimu/jimu/internal/project"
	"github.com/go-jimu/jimu/internal/rules"
)

var messageShape = regexp.MustCompile(`^[^ ].*[^.]\. [A-Z][^;]*; [a-z][^;]*\.$`)

func TestEveryRuleHasFixturesForAndAgainst(t *testing.T) {
	t.Parallel()
	for _, r := range rules.All() {
		if r.Analyzer == nil {
			continue
		}
		t.Run(r.ID, func(t *testing.T) {
			t.Parallel()
			dir, err := filepath.Abs(filepath.Join("testdata", r.ID))
			if err != nil {
				t.Fatal(err)
			}
			if _, err := os.Stat(filepath.Join(dir, "go.mod")); err != nil {
				t.Fatalf("rule %s has no fixture module at %s", r.ID, dir)
			}
			assertMarkers(t, dir)
			p, err := project.Load(t.Context(), project.Config{Dir: dir, Patterns: []string{"./..."}, Mode: project.ModeSyntax})
			if err != nil {
				t.Fatalf("Load: %v", err)
			}
			reported := 0
			for _, res := range analysistest.Run(t, dir, r.Analyzer(p.Model), "./...") {
				for _, d := range res.Diagnostics {
					reported++
					assertGuiding(t, d.Message)
				}
			}
			if reported == 0 {
				t.Errorf("rule %s reported nothing on its fixture", r.ID)
			}
		})
	}
}

func assertMarkers(t *testing.T, dir string) {
	t.Helper()
	var want, allowed int
	err := filepath.WalkDir(dir, func(path string, d os.DirEntry, err error) error {
		if err != nil || d.IsDir() || !strings.HasSuffix(path, ".go") {
			return err
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		want += strings.Count(string(data), "// want ")
		allowed += strings.Count(string(data), "// allowed")
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if want == 0 || allowed == 0 {
		t.Errorf("fixture %s has %d cases against the rule (// want) and %d for it (// allowed); it needs both", dir, want, allowed)
	}
}

var negation = regexp.MustCompile(`(?i)\b(not|never|no|don't|doesn't|cannot|can't|mustn't|avoid|forbid\w*|prohibit\w*|disallow\w*)\b`)

func assertGuiding(t *testing.T, msg string) {
	t.Helper()
	if !messageShape.MatchString(msg) {
		t.Errorf("message %q does not read \"<found>. <Target>; <change>.\"", msg)
		return
	}
	_, guidance, _ := strings.Cut(msg, ". ")
	if negation.MatchString(guidance) {
		t.Errorf("message %q names what to avoid; state the target and the change that reaches it", msg)
	}
}
