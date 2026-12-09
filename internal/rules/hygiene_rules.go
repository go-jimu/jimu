package rules

import (
	"fmt"
	"go/token"
	"regexp"
	"sort"
	"strings"

	"golang.org/x/tools/go/analysis"

	"github.com/go-jimu/jimu/internal/project"
)

var readmePointers = Rule{
	ID:        "hygiene/readme-pointers",
	Checks:    "comments citing `\"<Heading>\" in README.md` point at a real heading",
	Severity:  SeverityError,
	Stage:     StageExperimental,
	Mechanism: MechArtifact,
	Cost:      CostArtifacts,
	Scope:     ScopeGlobal,
	Global:    joinGlobal(pointerAnalyzer, checkReadmePointers),
}

type readmePointer struct {
	heading string
	pos     token.Position
}

var (
	readmeCitation = regexp.MustCompile(`"([^"]+)"\s+in\s+README\.md`)
	whitespace     = regexp.MustCompile(`\s+`)
)

var pointerAnalyzer = &analysis.Analyzer{
	Name: "jimu_readme_pointers",
	Doc:  "Records the README.md headings that comments cite.",
	Run: func(pass *analysis.Pass) (any, error) {
		var out []readmePointer
		for _, file := range pass.Files {
			for _, cg := range file.Comments {
				text := whitespace.ReplaceAllString(cg.Text(), " ")
				for _, m := range readmeCitation.FindAllStringSubmatch(text, -1) {
					out = append(out, readmePointer{heading: m[1], pos: pass.Fset.Position(cg.Pos())})
				}
			}
		}
		return out, nil
	},
}

func checkReadmePointers(m *project.Model, facts []any) []Finding {
	headings := map[string]bool{}
	if m.Artifacts.Readme != nil {
		headings = m.Artifacts.Readme.Headings
	}
	var out []Finding
	seen := map[token.Position]bool{}
	for _, f := range facts {
		pointers, _ := f.([]readmePointer)
		for _, p := range pointers {
			if headings[p.heading] || seen[p.pos] {
				continue
			}
			seen[p.pos] = true
			found := fmt.Sprintf("comment cites %q in README.md, which has no such heading", p.heading)
			if m.Artifacts.Readme == nil {
				found = fmt.Sprintf("comment cites %q in README.md, and the module root has no README.md", p.heading)
			}
			out = append(out, Finding{Position: p.pos, Message: Message(found, Guidance{
				Target: "A comment that cites README.md names a heading the module root's README.md has, word for word",
				Change: "cite the current heading" + nearest(p.heading, headings) + ", or add the section to README.md",
			})})
		}
	}
	return out
}

func nearest(heading string, headings map[string]bool) string {
	lower := strings.ToLower(heading)
	var matches []string
	for h := range headings {
		if strings.Contains(strings.ToLower(h), lower) {
			matches = append(matches, h)
		}
	}
	if len(matches) == 0 {
		return ""
	}
	sort.Strings(matches)
	return fmt.Sprintf(" (%q)", matches[0])
}
