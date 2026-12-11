package main

import (
	"fmt"
	"io"
	"sort"
	"strings"
)

// Finding is one diagnostic of a lint run.
type Finding struct {
	Rule     string `json:"rule"`
	Severity string `json:"severity"`
	File     string `json:"file"`
	Line     int    `json:"line"`
	Message  string `json:"message"`
}

// Exemption is one entry of a service's jimu.lint.json.
type Exemption struct {
	Rule   string `json:"rule"`
	Scope  string `json:"scope"`
	Reason string `json:"reason"`
}

// Run is what one version of jimu reported on a service, or why it reported nothing.
type Run struct {
	Findings []Finding
	// Problems are the exemption problems the run reported.
	Problems []string
	Err      string
}

// Service is one service with the runs of both versions.
type Service struct {
	Name       string
	Base, Head Run
	Exemptions []Exemption
}

// Diff is the change in one rule's findings on a service.
type Diff struct {
	Rule       string
	Base, Head int
	Appeared   []Finding
	Gone       []Finding
}

// Compare returns the rules whose findings differ or exist in either run, in rule order.
func Compare(base, head []Finding) []Diff {
	byRule := map[string]*Diff{}
	at := func(rule string) *Diff {
		if byRule[rule] == nil {
			byRule[rule] = &Diff{Rule: rule}
		}
		return byRule[rule]
	}
	seen := map[string]int{}
	for _, f := range base {
		at(f.Rule).Base++
		seen[key(f)]++
	}
	for _, f := range head {
		d := at(f.Rule)
		d.Head++
		if seen[key(f)] > 0 {
			seen[key(f)]--
			continue
		}
		d.Appeared = append(d.Appeared, f)
	}
	for _, f := range base {
		if seen[key(f)] > 0 {
			seen[key(f)]--
			at(f.Rule).Gone = append(at(f.Rule).Gone, f)
		}
	}
	diffs := make([]Diff, 0, len(byRule))
	for _, d := range byRule {
		diffs = append(diffs, *d)
	}
	sort.Slice(diffs, func(i, j int) bool { return diffs[i].Rule < diffs[j].Rule })
	return diffs
}

func key(f Finding) string {
	return fmt.Sprintf("%s\x00%s\x00%d", f.Rule, f.File, f.Line)
}

// Render writes the report of services as Markdown.
func Render(w io.Writer, base string, services []Service) {
	fmt.Fprintf(w, "# Census: %s against the working tree\n", base)
	for _, s := range services {
		fmt.Fprintf(w, "\n## %s\n\n", s.Name)
		if s.Base.Err != "" {
			fmt.Fprintf(w, "%s ran into an error, so every finding below counts as appeared:\n\n```text\n%s\n```\n\n", base, s.Base.Err)
		}
		if s.Head.Err != "" {
			fmt.Fprintf(w, "The working tree ran into an error:\n\n```text\n%s\n```\n", s.Head.Err)
			continue
		}
		diffs := Compare(s.Base.Findings, s.Head.Findings)
		fmt.Fprintf(w, "Findings: %d with %s, %d with the working tree.\n", len(s.Base.Findings), base, len(s.Head.Findings))
		if len(diffs) > 0 {
			fmt.Fprintf(w, "\n| Rule | %s | Working tree | Went | Appeared |\n|---|---|---|---|---|\n", base)
			for _, d := range diffs {
				fmt.Fprintf(w, "| `%s` | %d | %d | %d | %d |\n", d.Rule, d.Base, d.Head, len(d.Gone), len(d.Appeared))
			}
		}
		list(w, "Appeared", diffs, func(d Diff) []Finding { return d.Appeared })
		list(w, "Went", diffs, func(d Diff) []Finding { return d.Gone })
		if len(s.Exemptions) > 0 {
			fmt.Fprint(w, "\n### Exemptions the service records\n\n")
			for _, e := range s.Exemptions {
				fmt.Fprintf(w, "- `%s` at `%s`: %s\n", e.Rule, e.Scope, e.Reason)
			}
		}
		if len(s.Head.Problems) > 0 {
			fmt.Fprint(w, "\n### Exemption problems with the working tree\n\n")
			for _, p := range s.Head.Problems {
				fmt.Fprintf(w, "- %s\n", p)
			}
		}
	}
}

func list(w io.Writer, title string, diffs []Diff, pick func(Diff) []Finding) {
	var lines []string
	for _, d := range diffs {
		for _, f := range pick(d) {
			lines = append(lines, fmt.Sprintf("- `%s` %s:%d: %s", f.Rule, f.File, f.Line, firstSentence(f.Message)))
		}
	}
	if len(lines) == 0 {
		return
	}
	fmt.Fprintf(w, "\n### %s\n\n%s\n", title, strings.Join(lines, "\n"))
}

func firstSentence(message string) string {
	if i := strings.Index(message, ". "); i > 0 {
		return message[:i+1]
	}
	return message
}
