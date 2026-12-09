package rules

import (
	"fmt"
	"go/ast"
	"go/token"
	"reflect"
	"regexp"
	"sort"
	"strings"

	"golang.org/x/tools/go/analysis"

	"github.com/go-jimu/jimu/internal/project"
)

var readmePointers = Rule{
	ID:        "hygiene/readme-pointers",
	Kind:      KindStyle,
	Checks:    "comments citing `\"<Heading>\" in README.md` point at a real heading",
	Severity:  SeverityError,
	Mechanism: MechArtifact,
	Cost:      CostArtifacts,
	Scope:     ScopeGlobal,
	Global:    joinGlobal(pointerAnalyzer, checkReadmePointers),
}

type readmePointer struct {
	Heading string
	Pos     token.Position
}

var (
	readmeCitation = regexp.MustCompile(`"([^"]+)"\s+in\s+README\.md`)
	whitespace     = regexp.MustCompile(`\s+`)
)

var pointerAnalyzer = &analysis.Analyzer{
	Name:       "jimu_readme_pointers",
	Doc:        "Records the README.md headings that comments cite.",
	ResultType: reflect.TypeFor[[]readmePointer](),
	Run: func(pass *analysis.Pass) (any, error) {
		var out []readmePointer
		for _, file := range pass.Files {
			for _, cg := range file.Comments {
				text, lines := commentLines(cg)
				for _, m := range readmeCitation.FindAllStringSubmatchIndex(text, -1) {
					heading := strings.TrimSpace(whitespace.ReplaceAllString(text[m[2]:m[3]], " "))
					out = append(out, readmePointer{Heading: heading, Pos: pass.Fset.Position(lineAt(lines, m[0]))})
				}
			}
		}
		return out, nil
	},
}

// commentLine is where one source line of a comment group starts, in the group's text and in the file.
type commentLine struct {
	at  int
	pos token.Pos
}

// commentLines joins the lines of cg without comment markers and records where each line starts.
func commentLines(cg *ast.CommentGroup) (string, []commentLine) {
	var b strings.Builder
	var lines []commentLine
	for _, c := range cg.List {
		body, pos := c.Text[2:], c.Pos()
		if strings.HasPrefix(c.Text, "/*") {
			body = strings.TrimSuffix(body, "*/")
		}
		for line := range strings.SplitSeq(body, "\n") {
			lines = append(lines, commentLine{at: b.Len(), pos: pos})
			b.WriteString(line)
			b.WriteByte('\n')
			pos += token.Pos(len(line) + 1)
		}
	}
	return b.String(), lines
}

// lineAt returns the file position of the comment line holding offset at of the group's text.
func lineAt(lines []commentLine, at int) token.Pos {
	pos := lines[0].pos
	for _, l := range lines {
		if l.at > at {
			break
		}
		pos = l.pos
	}
	return pos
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
			if headings[p.Heading] || seen[p.Pos] {
				continue
			}
			seen[p.Pos] = true
			found := fmt.Sprintf("comment cites %q in README.md, which has no such heading", p.Heading)
			if m.Artifacts.Readme == nil {
				found = fmt.Sprintf("comment cites %q in README.md, and the module root has no README.md", p.Heading)
			}
			out = append(out, Finding{Position: p.Pos, Message: Message(found, Guidance{
				Design: "A comment that cites README.md names a heading the module root's README.md has, word for word",
				Change: "Cite the current heading" + nearest(p.Heading, headings) + ", or add the section to README.md",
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
