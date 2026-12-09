package explain

import (
	"errors"
	"fmt"
	"io"
	"strings"

	"github.com/go-jimu/jimu/internal/rules"
)

// ErrUnknown reports a name that is neither a rule, a group, a document nor a topic.
var ErrUnknown = errors.New("unknown name")

// Write prints the explanation of name to w: the index when name is empty, else a group, a rule, a document or a topic.
func Write(w io.Writer, name string) error {
	switch {
	case name == "":
		writeIndex(w)
		return nil
	case isGroup(name):
		writeGroup(w, strings.TrimSuffix(name, "/*"))
		return nil
	}
	if r, ok := rules.Lookup(name); ok {
		if r.ID != name {
			fmt.Fprintf(w, "%s\n\n", rules.Renamed(name, r))
		}
		return writeRule(w, r)
	}
	d, s, ok := Lookup(name)
	switch {
	case !ok:
		return fmt.Errorf("%w %q", ErrUnknown, name)
	case s == nil:
		_, err := io.WriteString(w, d.Body)
		return err
	}
	writeSection(w, d, *s)
	return nil
}

func isGroup(name string) bool {
	group := strings.TrimSuffix(name, "/*")
	return !strings.Contains(group, "/") && len(rules.InGroup(group)) > 0
}

func writeIndex(w io.Writer) {
	fmt.Fprintln(w, "Documents (go tool jimu explain <name>):")
	fmt.Fprintln(w)
	var topics []string
	for _, d := range Documents() {
		fmt.Fprintf(w, "  %-14s %s\n", d.Name, d.Title)
		for _, s := range d.Sections {
			if !s.IsRule() && d.Name != workflow {
				topics = append(topics, s.Name)
			}
		}
	}
	fmt.Fprintln(w, "\nJudgment topics (go tool jimu explain <topic>):")
	fmt.Fprintln(w)
	wrap(w, topics)
	fmt.Fprintln(w, "\nRule groups (go tool jimu explain <group> lists its rules, <group>/<rule> explains one):")
	fmt.Fprintln(w)
	var groups []string
	for _, g := range rules.Groups() {
		groups = append(groups, fmt.Sprintf("%s (%d)", g, len(rules.InGroup(g))))
	}
	wrap(w, groups)
}

func wrap(w io.Writer, items []string) {
	line := " "
	for i, item := range items {
		if i < len(items)-1 {
			item += ","
		}
		if len(line)+1+len(item) > 78 {
			fmt.Fprintln(w, line)
			line = " "
		}
		line += " " + item
	}
	fmt.Fprintln(w, line)
}

func writeGroup(w io.Writer, group string) {
	fmt.Fprintf(w, "%s rules (go tool jimu explain <rule> for one):\n\n", group)
	for _, r := range rules.InGroup(group) {
		fmt.Fprintf(w, "  %-40s %-8s %s\n", r.ID, r.Severity, r.Checks)
	}
}

func writeRule(w io.Writer, r rules.Rule) error {
	fmt.Fprintf(w, "%s\n\n", r.ID)
	fmt.Fprintf(w, "Kind:      %s\n", r.Kind)
	fmt.Fprintf(w, "Checks:    %s\n", r.Checks)
	fmt.Fprintf(w, "Severity:  %s\n", severityText(r))
	fmt.Fprintf(w, "Active:    %s\n", activeText(r))
	fmt.Fprintf(w, "Mechanism: %s, cost %s, %s scope\n", r.Mechanism, r.Cost, r.Scope)
	if r.Kind == rules.KindContract {
		fmt.Fprintf(w, "Contract:  %s states it\n", r.GoDoc.Command())
		return nil
	}
	d, s, ok := Lookup(r.ID)
	if !ok || s == nil {
		return fmt.Errorf("rule %s has no section in an embedded document", r.ID)
	}
	fmt.Fprintln(w)
	writeSection(w, d, *s)
	return nil
}

func writeSection(w io.Writer, d Document, s Section) {
	fmt.Fprintf(w, "# %s (go tool jimu explain %s)\n\n", d.Title, d.Name)
	if d.Opening != "" {
		fmt.Fprintf(w, "%s\n\n", d.Opening)
	}
	fmt.Fprint(w, s.Body)
}

func severityText(r rules.Rule) string {
	if r.Severity == rules.SeverityError {
		return "error, fails lint"
	}
	return "warning, informs without failing lint"
}

func activeText(r rules.Rule) string {
	if len(r.When) == 0 {
		return "always"
	}
	return "when the service uses " + r.WhenText()
}
