package feedback_test

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/go-jimu/jimu/internal/feedback"
	"github.com/go-jimu/jimu/internal/usage"
)

func TestGuideCarriesTheTitleTheBodyAndTheCommands(t *testing.T) {
	for _, kind := range feedback.Kinds {
		t.Run(kind.Name, func(t *testing.T) {
			guide, err := feedback.New(kind, feedback.Environment{Jimu: "v0.4.0", Go: "go1.26.0 linux/amd64"})
			if err != nil {
				t.Fatal(err)
			}
			title := "feedback(" + kind.Name + "): <summary>"
			for _, want := range []string{
				title,
				guide.Body,
				"gh issue list -R go-jimu/jimu --state all --search",
				`gh issue create -R go-jimu/jimu --title "` + title + `" --body-file <file>`,
				"once they agree",
				"leave out the service's module",
			} {
				if !strings.Contains(guide.Text, want) {
					t.Errorf("the guide lacks %q:\n%s", want, guide.Text)
				}
			}
			for _, section := range kind.Sections {
				if !strings.Contains(guide.Body, "## "+section.Title+"\n") {
					t.Errorf("the body lacks the section %q:\n%s", section.Title, guide.Body)
				}
			}
			if !strings.HasSuffix(guide.Body, "## Environment\n\n- jimu: v0.4.0\n- go: go1.26.0 linux/amd64\n") {
				t.Errorf("the body does not end with the environment outside a service:\n%s", guide.Body)
			}
		})
	}
}

func TestReadDescribesTheServiceWithoutNamingIt(t *testing.T) {
	dir := t.TempDir()
	gomod := "module example.com/zebra/quokka\n\ngo 1.26.0\n\nrequire (\n\tgithub.com/go-jimu/components v1.0.6\n\tgithub.com/go-jimu/jimu v0.3.0\n)\n"
	if err := os.WriteFile(filepath.Join(dir, "go.mod"), []byte(gomod), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, pkg := range []string{"task", "outbox"} {
		if err := os.MkdirAll(filepath.Join(dir, "internal", "pkg", "runtime", pkg), 0o755); err != nil {
			t.Fatal(err)
		}
	}

	env, err := feedback.Read(dir, "(devel)")
	if err != nil {
		t.Fatal(err)
	}
	guide, err := feedback.New(feedback.Kinds[0], env)
	if err != nil {
		t.Fatal(err)
	}

	if want := "- jimu: v0.3.0\n- go: " + env.Go + "\n- components: v1.0.6\n- capabilities: outbox, tasks\n"; !strings.HasSuffix(guide.Body, want) {
		t.Errorf("the body does not end with %q:\n%s", want, guide.Body)
	}
	if strings.Contains(guide.Text, "zebra") || strings.Contains(guide.Text, "quokka") {
		t.Errorf("the guide names the service:\n%s", guide.Text)
	}
}

func TestReadOutsideAServiceKnowsJimuAlone(t *testing.T) {
	env, err := feedback.Read(t.TempDir(), "(devel)")
	if err != nil {
		t.Fatal(err)
	}
	guide, err := feedback.New(feedback.Kinds[0], env)
	if err != nil {
		t.Fatal(err)
	}
	if env.Service || !strings.Contains(guide.Body, "- jimu: unknown\n") || strings.Contains(guide.Body, "components") {
		t.Errorf("service = %v, body:\n%s", env.Service, guide.Body)
	}
}

func TestLookupRefusesAnUnknownKind(t *testing.T) {
	_, err := feedback.Lookup("bug")
	if !errors.Is(err, usage.ErrUsage) || !strings.Contains(err.Error(), "choose from problem, question, idea, praise") {
		t.Fatalf("error = %v, want a usage error that lists the kinds", err)
	}
}
