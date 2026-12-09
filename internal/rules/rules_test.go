package rules_test

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"golang.org/x/tools/go/analysis/analysistest"

	"github.com/go-jimu/jimu/internal/project"
	"github.com/go-jimu/jimu/internal/rules"
)

var (
	designShape = regexp.MustCompile(`^[^ ].*[^.]\. [A-Z][^:]*[^ ]: [a-z].*[^.]\. [A-Z].*[^.]\.$`)
	plainShape  = regexp.MustCompile(`^[^ ].*[^.]\. [A-Z][^:]*[^.]\. [A-Z].*[^.]\.$`)
)

func TestEveryRuleHasFixturesForAndAgainst(t *testing.T) {
	t.Parallel()
	for _, r := range rules.All() {
		analyzer := r.Analyzer
		if analyzer == nil && r.Global != nil && r.Mechanism != rules.MechArtifact {
			analyzer = r.Global.Facts
		}
		if analyzer == nil {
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
			if !r.Active(p.Model) {
				t.Errorf("rule %s is inactive on its fixture: the fixture uses none of %s, so a full run never reaches the rule", r.ID, r.WhenText())
			}
			reported := 0
			var facts []any
			for _, res := range analysistest.Run(t, dir, analyzer(p.Model), "./...") {
				facts = append(facts, res.Result)
				for _, d := range res.Diagnostics {
					reported++
					assertGuiding(t, r, d.Message)
				}
			}
			if r.Global != nil {
				assertGlobal(t, r, dir, r.Global.Run(p.Model, facts))
			}
			if reported == 0 && r.Analyzer != nil {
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
		want += strings.Count(string(data), "// want ") + strings.Count(string(data), "// global `")
		allowed += strings.Count(string(data), "// allowed")
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if want == 0 || allowed == 0 {
		t.Errorf("fixture %s has %d cases against the rule (// want or // global) and %d for it (// allowed); it needs both", dir, want, allowed)
	}
}

var negation = regexp.MustCompile(`(?i)\b(not|never|no|don't|doesn't|cannot|can't|mustn't|avoid|forbid\w*|prohibit\w*|disallow\w*)\b`)

func assertGuiding(t *testing.T, r rules.Rule, msg string) {
	t.Helper()
	switch r.Kind {
	case rules.KindDesign:
		if !designShape.MatchString(msg) {
			t.Errorf("%s: message %q does not read \"<found>. <Design misfit>: <DDD principle>. <Design change>.\"", r.ID, msg)
			return
		}
	case rules.KindContract:
		if !plainShape.MatchString(msg) {
			t.Errorf("%s: message %q does not read \"<found>. <Runtime consequence>. <Change>.\"", r.ID, msg)
			return
		}
	case rules.KindStyle:
		if !plainShape.MatchString(msg) {
			t.Errorf("%s: message %q does not read \"<found>. <Convention and its reason>. <Change>.\"", r.ID, msg)
			return
		}
	default:
		t.Errorf("%s: kind %q is none of design, contract, style", r.ID, r.Kind)
		return
	}
	_, guidance, _ := strings.Cut(msg, ". ")
	if negation.MatchString(guidance) {
		t.Errorf("%s: message %q names what to avoid; state the design and the change that reaches it", r.ID, msg)
	}
}

var globalMarker = regexp.MustCompile("// global ((?:`[^`]*`\\s*)+)$")

func assertGlobal(t *testing.T, r rules.Rule, dir string, findings []rules.Finding) {
	t.Helper()
	expected := map[string][]*regexp.Regexp{}
	err := filepath.WalkDir(dir, func(path string, d os.DirEntry, err error) error {
		if err != nil || d.IsDir() || !strings.HasSuffix(path, ".go") {
			return err
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		for i, line := range strings.Split(string(data), "\n") {
			m := globalMarker.FindStringSubmatch(line)
			if m == nil {
				continue
			}
			for _, pattern := range regexp.MustCompile("`[^`]*`").FindAllString(m[1], -1) {
				key := fmt.Sprintf("%s:%d", path, i+1)
				expected[key] = append(expected[key], regexp.MustCompile(strings.Trim(pattern, "`")))
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(expected) == 0 {
		t.Errorf("fixture %s has no // global markers for the rule's global phase", dir)
	}
	for _, f := range findings {
		assertGuiding(t, r, f.Message)
		key := fmt.Sprintf("%s:%d", f.Position.Filename, f.Position.Line)
		matched := false
		for i, re := range expected[key] {
			if re.MatchString(f.Message) {
				expected[key] = append(expected[key][:i], expected[key][i+1:]...)
				matched = true
				break
			}
		}
		if !matched {
			t.Errorf("%s: unexpected global finding %q", key, f.Message)
		}
	}
	for key, rest := range expected {
		for _, re := range rest {
			t.Errorf("%s: no global finding matched %q", key, re)
		}
	}
}
