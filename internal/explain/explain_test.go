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

var judgmentTopics = []string{
	"workflow", "aggregate-boundaries", "best-effort-vs-must-run", "optimistic-vs-pessimistic-locking",
	"port-and-acl", "read-models", "polling-deadlines", "expand-contract",
}

func TestWrite(t *testing.T) {
	tests := []struct {
		name string
		arg  string
		want []string
	}{
		{"no argument lists rules and topics", "", []string{"Rules", "arch/layer-direction", "test/no-prod-import-test-pkgs", "Topics", "workflow", "expand-contract"}},
		{"a group lists its rules", "arch", []string{"arch rules", "arch/context-isolation", "arch/forbidden-deps"}},
		{"a group pattern lists its rules", "test/*", []string{"test rules", "test/no-prod-import-test-pkgs"}},
		{"a rule prints its metadata and document", "arch/domain-denylist", []string{"arch/domain-denylist", "Status:    experimental", "## Example", "## Moving existing code"}},
		{"a topic prints its document", "workflow", []string{"make verify", "jimu@latest new", "go tool jimu add", "go tool jimu lint ./...", "jimu.lint.json"}},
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

func TestWriteGroupListsOnlyThatGroup(t *testing.T) {
	var out bytes.Buffer
	if err := explain.Write(&out, "test"); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(out.String(), "arch/") {
		t.Errorf("group test lists arch rules:\n%s", out.String())
	}
}

func TestWriteUnknownName(t *testing.T) {
	for _, name := range []string{"arch/nope", "nope", "../rules/arch/layer-direction"} {
		if err := explain.Write(&bytes.Buffer{}, name); !errors.Is(err, explain.ErrUnknown) {
			t.Errorf("Write(%q) = %v, want ErrUnknown", name, err)
		}
	}
}

func TestEveryJudgmentTopicIsEmbedded(t *testing.T) {
	for _, topic := range judgmentTopics {
		if _, err := explain.Topic(topic); err != nil {
			t.Errorf("topic %s: %v", topic, err)
		}
	}
}

var negation = regexp.MustCompile(`(?i)\b(not|never|no|don't|doesn't|cannot|can't|mustn't|avoid|forbid\w*|prohibit\w*|disallow\w*)\b`)

func TestEveryRuleDocumentLeadsWithTheTarget(t *testing.T) {
	for _, r := range rules.All() {
		doc, err := explain.RuleDoc(r.ID)
		if err != nil {
			t.Errorf("%s has no explain document: %v", r.ID, err)
			continue
		}
		assertOpensWithTarget(t, r.ID, doc)
		example := strings.Index(doc, "\n## Example\n")
		moving := strings.Index(doc, "\n## Moving existing code\n")
		if example < 0 || moving < example || !strings.Contains(doc[example:moving], "```go") {
			t.Errorf("%s: document needs a target paragraph, then \"## Example\" with a Go block, then \"## Moving existing code\"", r.ID)
		}
	}
}

func TestEveryTopicLeadsWithTheTarget(t *testing.T) {
	for _, topic := range explain.Topics() {
		doc, err := explain.Topic(topic)
		if err != nil {
			t.Fatal(err)
		}
		assertOpensWithTarget(t, topic, doc)
	}
}

func assertOpensWithTarget(t *testing.T, name, doc string) {
	t.Helper()
	paragraphs := strings.Split(strings.TrimSpace(doc), "\n\n")
	if len(paragraphs) < 2 || !strings.HasPrefix(paragraphs[0], "# ") {
		t.Errorf("%s: document opens with a \"# \" title and a target paragraph", name)
		return
	}
	if lead := paragraphs[1]; negation.MatchString(lead) {
		t.Errorf("%s: opening paragraph %q names what to avoid; open with the target state and its reason", name, lead)
	}
}
