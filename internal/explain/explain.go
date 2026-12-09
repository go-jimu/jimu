package explain

import (
	"embed"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"path"
	"sort"
	"strings"

	"github.com/go-jimu/jimu/internal/rules"
)

//go:embed docs
var docs embed.FS

// ErrUnknown reports a name that is neither a rule, a group nor a topic.
var ErrUnknown = errors.New("unknown name")

// Write prints the explanation of name to w: every rule and topic when name is empty, else a group, a rule or a topic.
func Write(w io.Writer, name string) error {
	switch {
	case name == "":
		return writeIndex(w)
	case isGroup(name):
		writeGroup(w, strings.TrimSuffix(name, "/*"))
		return nil
	}
	if r, ok := rules.Lookup(name); ok {
		return writeRule(w, r)
	}
	if body, err := Topic(name); err == nil {
		_, err := io.WriteString(w, body)
		return err
	}
	return fmt.Errorf("%w %q", ErrUnknown, name)
}

// RuleDoc returns the embedded explanation of a rule.
func RuleDoc(id string) (string, error) {
	data, err := docs.ReadFile(path.Join("docs", "rules", id+".md"))
	return string(data), err
}

// Topic returns the embedded document of a judgment topic.
func Topic(name string) (string, error) {
	if strings.ContainsAny(name, "/.") {
		return "", fs.ErrNotExist
	}
	data, err := docs.ReadFile(path.Join("docs", "topics", name+".md"))
	return string(data), err
}

// Topics returns the names of the embedded topics, sorted.
func Topics() []string {
	entries, err := docs.ReadDir("docs/topics")
	if err != nil {
		return nil
	}
	var names []string
	for _, e := range entries {
		names = append(names, strings.TrimSuffix(e.Name(), ".md"))
	}
	sort.Strings(names)
	return names
}

func isGroup(name string) bool {
	group := strings.TrimSuffix(name, "/*")
	return !strings.Contains(group, "/") && len(rules.InGroup(group)) > 0
}

func writeIndex(w io.Writer) error {
	fmt.Fprintln(w, "Rules (go tool jimu explain <rule> or <group>):")
	for _, g := range rules.Groups() {
		fmt.Fprintf(w, "\n%s\n", g)
		for _, r := range rules.InGroup(g) {
			fmt.Fprintf(w, "  %-40s %-12s %s\n", r.ID, r.Stage, r.Checks)
		}
	}
	fmt.Fprintln(w, "\nTopics (go tool jimu explain <topic>):")
	fmt.Fprintln(w)
	for _, t := range Topics() {
		body, err := Topic(t)
		if err != nil {
			return err
		}
		fmt.Fprintf(w, "  %-40s %s\n", t, title(body))
	}
	return nil
}

func writeGroup(w io.Writer, group string) {
	fmt.Fprintf(w, "%s rules (go tool jimu explain <rule> for one):\n\n", group)
	for _, r := range rules.InGroup(group) {
		fmt.Fprintf(w, "  %-40s %-12s %s\n", r.ID, r.Stage, r.Checks)
	}
}

func writeRule(w io.Writer, r rules.Rule) error {
	body, err := RuleDoc(r.ID)
	if err != nil {
		return fmt.Errorf("rule %s has no embedded explanation: %w", r.ID, err)
	}
	fmt.Fprintf(w, "%s\n\n", r.ID)
	fmt.Fprintf(w, "Checks:    %s\n", r.Checks)
	fmt.Fprintf(w, "Status:    %s\n", statusText(r))
	fmt.Fprintf(w, "Active:    %s\n", activeText(r))
	fmt.Fprintf(w, "Mechanism: %s, cost %s, %s scope\n\n", r.Mechanism, r.Cost, r.Scope)
	_, err = io.WriteString(w, body)
	return err
}

func statusText(r rules.Rule) string {
	if r.Stage == rules.StageExperimental && r.Severity == rules.SeverityError {
		return "experimental, reports a warning now and an error from the next minor version"
	}
	return fmt.Sprintf("%s, reports %s", r.Stage, r.Effective())
}

func activeText(r rules.Rule) string {
	if len(r.When) == 0 {
		return "always"
	}
	return "when the service uses " + r.WhenText()
}

func title(body string) string {
	first, _, _ := strings.Cut(body, "\n")
	return strings.TrimSpace(strings.TrimPrefix(first, "#"))
}
