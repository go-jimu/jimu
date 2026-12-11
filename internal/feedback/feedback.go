package feedback

import (
	_ "embed"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"text/template"

	"github.com/go-jimu/jimu/internal/project"
	"github.com/go-jimu/jimu/internal/skeleton"
	"github.com/go-jimu/jimu/internal/usage"
)

// Repository is where feedback goes.
const Repository = "go-jimu/jimu"

const (
	jimuModule       = "github.com/go-jimu/jimu"
	componentsModule = "github.com/go-jimu/components"
)

//go:embed guide.md.tmpl
var guideTemplate string

// Kind is one sort of feedback, with the sections its issue body opens with.
type Kind struct {
	Name    string
	Summary string
	// Sections are the headings of the body, each with what to write under it.
	Sections []Section
}

// Section is a heading of the issue body and the prompt for its text.
type Section struct {
	Title  string
	Prompt string
}

const (
	leadPrompt = "<why the code has this shape: an earlier finding of another rule, a guide or generated code it followed; `nothing` when it was your first form>"
	pastPrompt = "<what the service does today: the code you changed to quiet the finding, the entry in `jimu.lint.json`, or `blocked`>"
)

// Kinds lists every kind of feedback in the order jimu feedback lists them.
var Kinds = []Kind{
	{
		Name: "problem", Summary: "A problem is something jimu did wrong or made hard: a lint finding on correct code, a violation no rule reports, generated code that fails, a message or document that misleads. A finding you accept whose conforming form you could not find is a question.",
		Sections: []Section{
			{"What happened", "<the command you ran, the rule ID for a lint finding, and what jimu printed>"},
			{"What you expected", "<what jimu should have done, and why>"},
			{"What led here", leadPrompt},
			{"How you got past it", pastPrompt},
			{"Reproduce", "<the smallest steps from `jimu new`, in generic names>"},
		},
	},
	{
		Name: "question", Summary: "A question is a finding you accept whose conforming form you could not find: the rule is right, and its message and `go tool jimu explain <rule>` leave open how to write your case.",
		Sections: []Section{
			{"What you are building", "<the case in generic names: which contexts, which layer, what the code has to do>"},
			{"The finding", "<the rule ID and what jimu printed>"},
			{"What you tried", "<each form you wrote and what jimu, the compiler or the design said to it>"},
			{"What led here", leadPrompt},
			{"How you got past it", pastPrompt},
		},
	},
	{
		Name: "idea", Summary: "An idea is something jimu could do: a rule, a command, a flag, a clearer message or document.",
		Sections: []Section{
			{"What you were doing", "<the task, and where jimu stopped helping>"},
			{"What would help", "<what jimu could do, as a command, rule or text>"},
			{"What you do today", "<the workaround, if there is one>"},
		},
	},
	{
		Name: "praise", Summary: "Praise names what worked, so it is kept: a rule that caught a real mistake, a guide that was enough, a command that saved work.",
		Sections: []Section{
			{"What worked", "<the command, rule or document, and what it did for you>"},
			{"Why it mattered", "<the mistake it prevented or the work it saved>"},
		},
	},
}

// Environment is what jimu can say about where it runs without naming the service.
type Environment struct {
	Jimu string
	Go   string
	// Components is the version of go-jimu/components the service requires; empty outside a service.
	Components string
	// Capabilities are the skeleton capabilities whose package the service has.
	Capabilities []string
	// Service reports whether dir holds a go.mod.
	Service bool
}

// Guide is what jimu feedback prints for one kind.
type Guide struct {
	Kind       Kind
	Repository string
	Title      string
	Body       string
	// Text is the Markdown guide, with Title and Body in it.
	Text string
}

// Lookup returns the kind named name, or a usage error that lists the kinds.
func Lookup(name string) (Kind, error) {
	var names []string
	for _, k := range Kinds {
		if k.Name == name {
			return k, nil
		}
		names = append(names, k.Name)
	}
	return Kind{}, usage.Wrap(fmt.Errorf("unknown kind of feedback %q; choose from %s", name, strings.Join(names, ", ")))
}

// Read returns the environment of the service in dir, or of jimu alone when dir holds no go.mod; running is the version of the running jimu.
func Read(dir, running string) (Environment, error) {
	env := Environment{Jimu: running, Go: runtime.Version() + " " + runtime.GOOS + "/" + runtime.GOARCH}
	gomod, err := project.ReadGoMod(dir)
	if errors.Is(err, fs.ErrNotExist) {
		return env, nil
	}
	if err != nil {
		return Environment{}, usage.Wrap(err)
	}
	env.Service = true
	for _, r := range gomod.Requires {
		switch r.Path {
		case jimuModule:
			env.Jimu = r.Version
		case componentsModule:
			env.Components = r.Version
		}
	}
	for _, c := range skeleton.Capabilities {
		if _, err := os.Stat(filepath.Join(dir, "internal", "pkg", "runtime", c.Package)); err == nil {
			env.Capabilities = append(env.Capabilities, c.Name)
		}
	}
	return env, nil
}

// New renders the guide for kind with env in the body's Environment section.
func New(kind Kind, env Environment) (Guide, error) {
	g := Guide{Kind: kind, Repository: Repository, Title: "feedback(" + kind.Name + "): <summary>", Body: body(kind, env)}
	tmpl, err := template.New("guide").Delims("[[", "]]").Option("missingkey=error").Parse(guideTemplate)
	if err != nil {
		return Guide{}, err
	}
	var text strings.Builder
	if err := tmpl.Execute(&text, g); err != nil {
		return Guide{}, err
	}
	g.Text = text.String()
	return g, nil
}

func body(kind Kind, env Environment) string {
	var b strings.Builder
	for _, s := range kind.Sections {
		fmt.Fprintf(&b, "## %s\n\n%s\n\n", s.Title, s.Prompt)
	}
	b.WriteString("## Environment\n\n")
	fmt.Fprintf(&b, "- jimu: %s\n- go: %s\n", orUnknown(env.Jimu), env.Go)
	if env.Service {
		fmt.Fprintf(&b, "- components: %s\n", orUnknown(env.Components))
		fmt.Fprintf(&b, "- capabilities: %s\n", orNone(strings.Join(env.Capabilities, ", ")))
	}
	return b.String()
}

func orUnknown(version string) string {
	if version == "" || version == "(devel)" {
		return "unknown"
	}
	return version
}

func orNone(list string) string {
	if list == "" {
		return "none"
	}
	return list
}
