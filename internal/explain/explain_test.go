package explain_test

import (
	"bytes"
	"errors"
	"regexp"
	"strings"
	"testing"

	"github.com/go-jimu/jimu/internal/explain"
	"github.com/go-jimu/jimu/internal/rules"
)

const wordBudget = 6000

var judgmentTopics = []string{
	"aggregate-boundaries", "best-effort-vs-must-run", "optimistic-vs-pessimistic-locking",
	"ports", "schema-layout", "read-models", "polling-deadlines", "expand-contract",
}

func TestWrite(t *testing.T) {
	tests := []struct {
		name string
		arg  string
		want []string
	}{
		{"no argument lists documents, topics and groups", "", []string{"Documents", "workflow", "layers", "Judgment topics", "expand-contract", "Rule groups", "arch (10)", "style"}},
		{"a group lists its rules", "arch", []string{"arch rules", "arch/context-isolation", "arch/pkg-runtime-modules"}},
		{"a group pattern lists its rules", "log/*", []string{"log rules", "log/no-pii-in-logs-or-oops"}},
		{"a rule prints its metadata, the document opening and its section", "arch/domain-denylist", []string{"arch/domain-denylist", "Kind:      design", "Severity:  error, fails lint", "go tool jimu explain layers", "## arch/domain-denylist"}},
		{"a style rule prints the style section", "wiring/no-init", []string{"Kind:      style", "go tool jimu explain style", "## wiring/no-init"}},
		{"a contract rule prints its go doc target and no section", "outbox/handler-name-unique", []string{"Kind:      contract", "Contract:  go doc github.com/go-jimu/components/event/outbox"}},
		{"a topic prints the document opening and its section", "ports", []string{"go tool jimu explain contexts", "## Ports"}},
		{"a workflow section prints by its name", "upgrading-jimu", []string{"## Upgrading jimu", "go get github.com/go-jimu/jimu@<version>"}},
		{"a document prints whole", "workflow", []string{"make verify", "jimu@latest new", "go tool jimu add", "go tool jimu lint ./...", "jimu.lint.json"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var out bytes.Buffer
			if err := explain.Write(&out, tt.arg); err != nil {
				t.Fatalf("Write(%q): %v", tt.arg, err)
			}
			for _, want := range tt.want {
				if !strings.Contains(out.String(), want) {
					t.Errorf("Write(%q) output lacks %q:\n%s", tt.arg, want, out.String())
				}
			}
		})
	}
}

func TestWriteIndexListsGroupsInsteadOfRules(t *testing.T) {
	var out bytes.Buffer
	if err := explain.Write(&out, ""); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(out.String(), "arch/layer-direction") {
		t.Errorf("index lists individual rules:\n%s", out.String())
	}
}

func TestWriteGroupListsOnlyThatGroup(t *testing.T) {
	var out bytes.Buffer
	if err := explain.Write(&out, "log"); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(out.String(), "arch/") {
		t.Errorf("group log lists arch rules:\n%s", out.String())
	}
}

func TestWriteUnknownName(t *testing.T) {
	for _, name := range []string{"arch/nope", "nope", "../rules/arch/layer-direction"} {
		if err := explain.Write(&bytes.Buffer{}, name); !errors.Is(err, explain.ErrUnknown) {
			t.Errorf("Write(%q) = %v, want ErrUnknown", name, err)
		}
	}
}

func TestEveryJudgmentTopicIsASection(t *testing.T) {
	for _, topic := range judgmentTopics {
		if _, s, ok := explain.Lookup(topic); !ok || s == nil {
			t.Errorf("topic %s is no section of a document", topic)
		}
	}
}

func TestEveryRuleHasOneSection(t *testing.T) {
	seen := map[string][]string{}
	for _, d := range explain.Documents() {
		for _, s := range d.Sections {
			seen[s.Name] = append(seen[s.Name], d.Name)
			if _, ok := rules.Lookup(s.Name); s.IsRule() && !ok {
				t.Errorf("%s: section %s names no registered rule", d.Name, s.Name)
			}
		}
	}
	for _, r := range rules.All() {
		docs := seen[r.ID]
		switch {
		case r.Kind == rules.KindContract && len(docs) > 0:
			t.Errorf("contract rule %s has a section in %q; its component's go doc states the contract", r.ID, docs)
		case r.Kind != rules.KindContract && len(docs) != 1:
			t.Errorf("%s has a section in %q, want exactly one document", r.ID, docs)
		case r.Kind == rules.KindStyle && docs[0] != "style":
			t.Errorf("style rule %s has its section in %s, want style", r.ID, docs[0])
		}
	}
	for name, docs := range seen {
		if len(docs) > 1 {
			t.Errorf("section %s appears in %q; section names are unique", name, docs)
		}
		if _, s, _ := explain.Lookup(name); s == nil || len(rules.InGroup(name)) > 0 {
			t.Errorf("section %s is shadowed by a document or rule group of the same name", name)
		}
	}
}

var (
	codeSpan    = regexp.MustCompile("`[^`]*`")
	sentenceEnd = regexp.MustCompile(`[.?!](\s|$)`)
)

func TestRuleSectionsAreShort(t *testing.T) {
	for _, d := range explain.Documents() {
		for _, s := range d.Sections {
			if !s.IsRule() {
				continue
			}
			_, text, _ := strings.Cut(s.Body, "\n")
			if strings.Contains(text, "```") {
				t.Errorf("%s: a rule section is prose; shared examples belong in a topic section of %s", s.Name, d.Name)
			}
			if n := len(sentenceEnd.FindAllString(codeSpan.ReplaceAllString(text, "x"), -1)); n < 1 || n > 5 {
				t.Errorf("%s: section has %d sentences, want 1 to 5", s.Name, n)
			}
		}
	}
}

func TestCorpusStaysWithinBudget(t *testing.T) {
	words := 0
	for _, d := range explain.Documents() {
		words += len(strings.Fields(d.Body))
	}
	if words > wordBudget {
		t.Errorf("explain documents hold %d words, budget %d: cut what an agent already knows", words, wordBudget)
	}
}

var negation = regexp.MustCompile(`(?i)\b(not|never|no|don't|doesn't|cannot|can't|mustn't|avoid|forbid\w*|prohibit\w*|disallow\w*)\b`)

func TestEveryDocumentOpensWithTheTarget(t *testing.T) {
	for _, d := range explain.Documents() {
		switch {
		case d.Title == "" || d.Opening == "":
			t.Errorf("%s: document opens with a \"# \" title and a target paragraph", d.Name)
		case negation.MatchString(d.Opening):
			t.Errorf("%s: opening paragraph %q names what to avoid; open with the target and its reason", d.Name, d.Opening)
		}
	}
}
