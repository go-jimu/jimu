package rules_test

import (
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"

	"github.com/go-jimu/jimu/internal/lint"
	"github.com/go-jimu/jimu/internal/rules"
)

var (
	wantMarker    = regexp.MustCompile(`(?:--|#|//) want "((?:[^"\\]|\\.)*)"`)
	allowedMarker = regexp.MustCompile(`(?:--|#|//) allowed\b`)
)

func TestEveryArtifactRuleHasFixturesForAndAgainst(t *testing.T) {
	t.Parallel()
	for _, r := range rules.All() {
		if r.Global == nil || r.Mechanism != rules.MechArtifact {
			continue
		}
		t.Run(r.ID, func(t *testing.T) {
			t.Parallel()
			dir, err := filepath.Abs(filepath.Join("testdata", r.ID))
			if err != nil {
				t.Fatal(err)
			}
			want, allowed := readArtifactMarkers(t, dir)
			if len(want) == 0 || allowed == 0 {
				t.Fatalf("fixture %s has %d cases against the rule (want) and %d for it (allowed); it needs both", dir, len(want), allowed)
			}
			res, err := lint.Run(t.Context(), lint.Config{Dir: dir, Patterns: []string{"./..."}, Rules: []rules.Rule{r}})
			if err != nil {
				t.Fatalf("Run: %v", err)
			}
			if len(res.LoadErrors) > 0 {
				t.Fatalf("fixture does not load: %q", res.LoadErrors)
			}
			for _, d := range res.Diagnostics {
				key := fmt.Sprintf("%s:%d", d.File, d.Line)
				pattern, ok := want[key]
				switch {
				case !ok:
					t.Errorf("%s: unexpected diagnostic: %s", key, d.Message)
				case !pattern.MatchString(d.Message):
					t.Errorf("%s: diagnostic %q does not match %q", key, d.Message, pattern)
				}
				delete(want, key)
				assertGuiding(t, r, d.Message)
				if d.Severity != r.Severity {
					t.Errorf("%s: diagnostic reports %s, want the rule's %s", key, d.Severity, r.Severity)
				}
			}
			for key, pattern := range want {
				t.Errorf("%s: no diagnostic matched %q", key, pattern)
			}
		})
	}
}

func readArtifactMarkers(t *testing.T, dir string) (map[string]*regexp.Regexp, int) {
	t.Helper()
	want := map[string]*regexp.Regexp{}
	allowed := 0
	err := filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(dir, path)
		for i, line := range strings.Split(string(data), "\n") {
			allowed += len(allowedMarker.FindAllString(line, -1))
			m := wantMarker.FindStringSubmatch(line)
			if m == nil {
				continue
			}
			pattern, err := strconv.Unquote(`"` + m[1] + `"`)
			if err != nil {
				return err
			}
			want[fmt.Sprintf("%s:%d", filepath.ToSlash(rel), i+1)] = regexp.MustCompile(pattern)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return want, allowed
}
