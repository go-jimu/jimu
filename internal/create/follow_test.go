package create_test

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/go-jimu/jimu/internal/create"
	"github.com/go-jimu/jimu/internal/skeleton"
	"golang.org/x/mod/modfile"
)

const (
	templateModule = "github.com/go-jimu/template"
	jimuModule     = "github.com/go-jimu/jimu"
	// templateOwned is the directory new writes whole: the template holds no file there that the skeleton lacks.
	templateOwned = "internal/pkg"
	// placeholderTopic marks the kafka.topics line a service replaces with the kinds it consumes.
	placeholderTopic = ".integration.v1.Placeholder"
)

// extended are the generated files a service edits on top of new, as jimu add does: the template only adds lines to them.
var extended = []string{
	"cmd/server/main.go",
	"configs/server/defaults.yml",
	"migrations/mysql/schema.sql",
}

// The skeleton with every capability is the infrastructure of the go-jimu/template checkout JIMU_TEMPLATE names; make follow runs it against the commit the Makefile pins.
func TestSkeletonFollowsTemplate(t *testing.T) {
	root := os.Getenv("JIMU_TEMPLATE")
	if root == "" {
		t.Skip("JIMU_TEMPLATE names no go-jimu/template checkout; run make follow")
	}
	var every []string
	for _, c := range skeleton.Capabilities {
		every = append(every, c.Name)
	}
	service, err := create.Plan(create.Request{
		Module:       templateModule,
		Dir:          filepath.Join(t.TempDir(), "template"),
		Capabilities: every,
		Jimu:         create.Jimu{Version: "v0.1.0"},
	})
	if err != nil {
		t.Fatal(err)
	}

	generated := map[string]bool{}
	for _, f := range service.Plan.Files {
		generated[f.Path] = true
		want, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(f.Path)))
		if errors.Is(err, fs.ErrNotExist) {
			t.Errorf("%s: the skeleton creates it and the template has no such file; remove it from the skeleton", f.Path)
			continue
		}
		if err != nil {
			t.Fatal(err)
		}
		switch {
		case f.Path == "go.mod":
			for _, problem := range requirementDrift(t, f.Data, want) {
				t.Errorf("go.mod: %s", problem)
			}
		case slices.Contains(extended, f.Path):
			if line, ok := firstMissingLine(string(f.Data), string(want)); !ok {
				t.Errorf("%s: the template has no line %q where the skeleton writes it; carry the template's text into the skeleton", f.Path, line)
			}
		case string(f.Data) != string(want):
			t.Errorf("%s: differs from the template at line %d; carry the template's file into the skeleton", f.Path, firstDifference(string(f.Data), string(want)))
		}
	}

	err = filepath.WalkDir(filepath.Join(root, filepath.FromSlash(templateOwned)), func(file string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		rel, err := filepath.Rel(root, file)
		if err != nil {
			return err
		}
		if rel = filepath.ToSlash(rel); !generated[rel] {
			t.Errorf("%s: the template has it and the skeleton does not create it; add it to a skeleton layer", rel)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

// requirementDrift reports each module the skeleton's go.mod requires, jimu aside, that the template's go.mod requires at another version or not at all.
func requirementDrift(t *testing.T, skeletonMod, templateMod []byte) []string {
	t.Helper()
	got, err := modfile.Parse("skeleton go.mod", skeletonMod, nil)
	if err != nil {
		t.Fatal(err)
	}
	want, err := modfile.Parse("template go.mod", templateMod, nil)
	if err != nil {
		t.Fatal(err)
	}
	versions := map[string]string{}
	for _, r := range want.Require {
		versions[r.Mod.Path] = r.Mod.Version
	}
	var problems []string
	if got.Go.Version != want.Go.Version {
		problems = append(problems, "the skeleton's go directive is "+got.Go.Version+" and the template's is "+want.Go.Version)
	}
	for _, r := range got.Require {
		if r.Mod.Path == jimuModule {
			continue
		}
		switch version, ok := versions[r.Mod.Path]; {
		case !ok:
			problems = append(problems, "the skeleton requires "+r.Mod.Path+" and the template does not")
		case version != r.Mod.Version:
			problems = append(problems, "the skeleton requires "+r.Mod.Path+" "+r.Mod.Version+" and the template "+version)
		}
	}
	return problems
}

// firstMissingLine reports the first line of generated, the placeholder topic aside, that extended does not hold in order, or ok when extended only adds lines.
func firstMissingLine(generated, extended string) (line string, ok bool) {
	rest := strings.Split(extended, "\n")
	for line := range strings.SplitSeq(generated, "\n") {
		if strings.Contains(line, placeholderTopic) {
			continue
		}
		at := slices.Index(rest, line)
		if at < 0 {
			return line, false
		}
		rest = rest[at+1:]
	}
	return "", true
}

// firstDifference returns the 1-based line where a and b first differ.
func firstDifference(a, b string) int {
	as, bs := strings.Split(a, "\n"), strings.Split(b, "\n")
	for i := range min(len(as), len(bs)) {
		if as[i] != bs[i] {
			return i + 1
		}
	}
	return min(len(as), len(bs)) + 1
}
