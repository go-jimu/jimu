package cli_test

import (
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/go-jimu/jimu/internal/rules"
)

const mutationDir = "testdata/mutations"

var unmutated = map[string]string{
	"contract/breaking":            "it compares two commits of a contract, where a mutation changes one tree; internal/rules/breaking_test.go covers it",
	"health/components-v1":         "it reports a service on an older components major, on which the rules keyed on components stay inactive; its fixture covers it",
	"health/retracted-deps":        "it reads the module proxy; internal/lint/health_test.go covers it against a fake proxy",
	"health/stale-deps":            "it reads the module proxy; internal/lint/health_test.go covers it against a fake proxy",
	"schema/table-owner-exclusive": "it activates only on services that use xorm, which the baseline service does not; its fixture in internal/rules/testdata covers it",
	"xorm/do-has-table-name":       "it activates only on services that use xorm, which the baseline service does not; its fixture in internal/rules/testdata covers it",
}

type mutation struct {
	rule  string
	name  string
	patch string
	want  *regexp.Regexp
	also  []string
}

func loadMutations(t *testing.T) []mutation {
	t.Helper()
	var out []mutation
	err := filepath.WalkDir(mutationDir, func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		rel, err := filepath.Rel(mutationDir, path)
		if err != nil {
			return err
		}
		rule, file := filepath.Split(filepath.ToSlash(rel))
		name, ok := strings.CutSuffix(file, ".patch")
		if !ok || strings.Count(rule, "/") != 2 {
			return fmt.Errorf("%s: a mutation is %s/<group>/<rule>/<case>.patch", path, mutationDir)
		}
		abs, err := filepath.Abs(path)
		if err != nil {
			return err
		}
		m := mutation{rule: strings.TrimSuffix(rule, "/"), name: name, patch: abs}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		if err := m.readHeader(string(data)); err != nil {
			return fmt.Errorf("%s: %w", path, err)
		}
		out = append(out, m)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func (m *mutation) readHeader(data string) error {
	header, _, ok := strings.Cut(data, "diff --git ")
	if !ok {
		return fmt.Errorf("no git diff follows the header")
	}
	for _, line := range strings.Split(strings.TrimSpace(header), "\n") {
		key, value, _ := strings.Cut(line, ": ")
		switch key {
		case "want":
			re, err := regexp.Compile(value)
			if err != nil {
				return err
			}
			m.want = re
		case "also":
			id, reason, _ := strings.Cut(value, " ")
			if strings.TrimSpace(reason) == "" {
				return fmt.Errorf("also: %s gives no reason why the rule reports the same change", id)
			}
			m.also = append(m.also, id)
		default:
			return fmt.Errorf("header line %q is neither want: <regexp> nor also: <rule> <reason>", line)
		}
	}
	if m.want == nil {
		return fmt.Errorf("the header has no want: <regexp> for the rule's message")
	}
	return nil
}

// Every registered rule has a mutation of the baseline service, or a reason in unmutated why a mutation cannot reach it.
func TestEveryRuleHasAMutation(t *testing.T) {
	mutated := map[string]bool{}
	for _, m := range loadMutations(t) {
		mutated[m.rule] = true
		for _, id := range append([]string{m.rule}, m.also...) {
			if _, ok := rules.Lookup(id); !ok {
				t.Errorf("%s/%s names %s, which is no registered rule", m.rule, m.name, id)
			}
		}
		if slices.Contains(m.also, m.rule) {
			t.Errorf("%s/%s lists its own rule under also", m.rule, m.name)
		}
	}
	for _, r := range rules.All() {
		_, excluded := unmutated[r.ID]
		switch {
		case mutated[r.ID] && excluded:
			t.Errorf("%s has a mutation and a reason in unmutated; keep one", r.ID)
		case !mutated[r.ID] && !excluded:
			t.Errorf("%s has no mutation in %s/%s; add a patch that breaks the rule on the baseline service, as docs/architecture.md (Rule mutations) describes", r.ID, mutationDir, r.ID)
		}
	}
	for id := range unmutated {
		if _, ok := rules.Lookup(id); !ok {
			t.Errorf("unmutated names %s, which is no registered rule", id)
		}
	}
}
