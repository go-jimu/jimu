package explain

import (
	"embed"
	"path"
	"sort"
	"strings"
)

//go:embed docs/*.md
var docs embed.FS

// workflow is the document that comes first in the index: how to work on a service.
const workflow = "workflow"

// Document is an embedded explain document: workflow or one principle document.
type Document struct {
	Name     string
	Title    string
	Opening  string
	Body     string
	Sections []Section
}

// Section is a "## " section of a document, named by the rule ID it holds or by the slug of its title.
type Section struct {
	Name string
	Body string
}

// IsRule reports whether the section explains a rule rather than a judgment topic.
func (s Section) IsRule() bool {
	return strings.Contains(s.Name, "/")
}

// Documents returns every embedded document, workflow first and the principle documents by name.
func Documents() []Document {
	entries, err := docs.ReadDir("docs")
	if err != nil {
		return nil
	}
	var out []Document
	for _, e := range entries {
		data, err := docs.ReadFile(path.Join("docs", e.Name()))
		if err != nil {
			continue
		}
		out = append(out, parse(strings.TrimSuffix(e.Name(), ".md"), string(data)))
	}
	sort.SliceStable(out, func(i, j int) bool {
		if (out[i].Name == workflow) != (out[j].Name == workflow) {
			return out[i].Name == workflow
		}
		return out[i].Name < out[j].Name
	})
	return out
}

// Lookup returns the document named name, or the document and section named name.
func Lookup(name string) (Document, *Section, bool) {
	for _, d := range Documents() {
		if d.Name == name {
			return d, nil, true
		}
		for i := range d.Sections {
			if d.Sections[i].Name == name {
				return d, &d.Sections[i], true
			}
		}
	}
	return Document{}, nil, false
}

func parse(name, body string) Document {
	d := Document{Name: name, Body: body}
	var (
		current *Section
		lines   []string
		fenced  bool
	)
	flush := func() {
		if current != nil {
			current.Body = strings.TrimSpace(strings.Join(lines, "\n")) + "\n"
			d.Sections = append(d.Sections, *current)
		}
	}
	for _, line := range strings.Split(body, "\n") {
		if strings.HasPrefix(line, "```") {
			fenced = !fenced
		}
		if !fenced && strings.HasPrefix(line, "## ") {
			flush()
			current = &Section{Name: sectionName(strings.TrimPrefix(line, "## "))}
			lines = nil
		}
		lines = append(lines, line)
	}
	flush()
	paragraphs := strings.Split(strings.TrimSpace(body), "\n\n")
	d.Title = strings.TrimSpace(strings.TrimPrefix(paragraphs[0], "#"))
	if len(paragraphs) > 1 && !strings.HasPrefix(paragraphs[1], "## ") {
		d.Opening = paragraphs[1]
	}
	return d
}

func sectionName(heading string) string {
	heading = strings.TrimSpace(heading)
	if strings.Contains(heading, "/") {
		return heading
	}
	return strings.ReplaceAll(strings.ToLower(heading), " ", "-")
}
