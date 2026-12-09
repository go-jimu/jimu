package cli_test

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"go/version"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"golang.org/x/mod/modfile"

	"github.com/go-jimu/jimu/internal/cli"
	"github.com/go-jimu/jimu/internal/create"
	"github.com/go-jimu/jimu/internal/skeleton"
	"github.com/go-jimu/jimu/internal/toolchain"
)

const (
	jimuModule = "github.com/go-jimu/jimu"
	// dependencyBudget is how many modules jimu may add to the template's go.mod; raising it needs a decision recorded in docs/architecture.md.
	dependencyBudget = 3
	// newestGo is the newest Go a service may need, the lowest services support.
	newestGo = "go1.26"
)

func addedModules(with, without []byte) ([]string, error) {
	fw, err := modfile.ParseLax("with/go.mod", with, nil)
	if err != nil {
		return nil, err
	}
	fo, err := modfile.ParseLax("without/go.mod", without, nil)
	if err != nil {
		return nil, err
	}
	before := map[string]bool{}
	for _, r := range fo.Require {
		before[r.Mod.Path] = true
	}
	var added []string
	for _, r := range fw.Require {
		if !before[r.Mod.Path] && r.Mod.Path != jimuModule {
			added = append(added, r.Mod.Path)
		}
	}
	slices.Sort(added)
	return added, nil
}

func checkBudget(with, without []byte, budget int) error {
	added, err := addedModules(with, without)
	if err != nil {
		return err
	}
	if len(added) > budget {
		return fmt.Errorf("jimu adds %d modules to the service's go.mod (%s); the budget is %d: drop the new dependency, or record the decision to raise the budget in docs/architecture.md and raise dependencyBudget", len(added), strings.Join(added, ", "), budget)
	}
	f, err := modfile.ParseLax("with/go.mod", with, nil)
	if err != nil {
		return err
	}
	return checkGo("the service's go directive", f.Go)
}

func checkGo(what string, g *modfile.Go) error {
	if g == nil {
		return nil
	}
	if v := "go" + g.Version; version.Compare(version.Lang(v), newestGo) > 0 {
		return fmt.Errorf("%s is %s; services support %s, so keep jimu and its dependencies at versions that need %s at most", what, g.Version, newestGo, newestGo)
	}
	return nil
}

func TestBudgetCheckFailsOverBudget(t *testing.T) {
	without := []byte("module example.com/svc\n\ngo 1.26.0\n\nrequire google.golang.org/protobuf v1.36.12\n")
	withinBudget := []byte("module example.com/svc\n\ngo 1.26.0\n\nrequire (\n\tgithub.com/go-jimu/jimu v0.2.0 // indirect\n\tgolang.org/x/mod v0.43.0 // indirect\n\tgolang.org/x/tools v0.53.0 // indirect\n\tgoogle.golang.org/protobuf v1.36.12\n)\n\ntool github.com/go-jimu/jimu\n")
	overBudget := []byte(strings.Replace(string(withinBudget), "\tgoogle.golang.org", "\tgolang.org/x/sync v0.25.0 // indirect\n\tgoogle.golang.org", 1))
	newerGo := []byte(strings.Replace(string(withinBudget), "go 1.26.0", "go 1.27.0", 1))
	tests := []struct {
		name string
		with []byte
		want string
	}{
		{"within budget", withinBudget, ""},
		{"a new module pushes the count over budget", overBudget, "jimu adds 3 modules to the service's go.mod (golang.org/x/mod, golang.org/x/sync, golang.org/x/tools); the budget is 2"},
		{"a newer go directive", newerGo, "the service's go directive is 1.27.0"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := checkBudget(tt.with, without, 2)
			if tt.want == "" && err != nil || tt.want != "" && (err == nil || !strings.Contains(err.Error(), tt.want)) {
				t.Errorf("checkBudget = %v, want %q", err, tt.want)
			}
		})
	}
}

// The modules jimu adds to the template's go.mod stay within budget and need Go 1.26 at most; set JIMU_BUDGET=1 to run it (network), with JIMU_BUDGET_SERVICE naming a template checkout or, unset, a service jimu new generates with every capability.
func TestDependencyBudget(t *testing.T) {
	if os.Getenv("JIMU_BUDGET") != "1" {
		t.Skip("set JIMU_BUDGET=1 to run the dependency budget check; make budget does")
	}
	t.Setenv("GOWORK", "off")
	t.Setenv("GOFLAGS", "-mod=mod")
	repo, err := filepath.Abs("../..")
	if err != nil {
		t.Fatal(err)
	}
	service := os.Getenv("JIMU_BUDGET_SERVICE")
	if service == "" {
		service = generated(t, repo)
	}
	with, without := filepath.Join(t.TempDir(), "with"), filepath.Join(t.TempDir(), "without")
	copyTree(t, service, with)
	copyTree(t, service, without)
	goCmd(t, with, "mod", "edit", "-require="+jimuModule+"@v0.0.0-00010101000000-000000000000", "-replace="+jimuModule+"="+repo, "-tool="+jimuModule)
	goCmd(t, with, "mod", "tidy")
	goCmd(t, without, "mod", "edit", "-droptool="+jimuModule, "-droprequire="+jimuModule, "-dropreplace="+jimuModule)
	goCmd(t, without, "mod", "tidy")
	withMod, withoutMod := readFile(t, filepath.Join(with, "go.mod")), readFile(t, filepath.Join(without, "go.mod"))
	added, err := addedModules(withMod, withoutMod)
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("jimu adds %d modules: %s", len(added), strings.Join(added, ", "))
	if err := checkBudget(withMod, withoutMod, dependencyBudget); err != nil {
		t.Error(err)
	}
	for _, m := range jimuModules(t, repo) {
		if err := checkGo(fmt.Sprintf("the go directive of %s %s", m.Path, m.Version), &modfile.Go{Version: m.GoVersion}); m.GoVersion != "" && err != nil {
			t.Error(err)
		}
	}
}

func generated(t *testing.T, repo string) string {
	t.Helper()
	dir := filepath.Join(t.TempDir(), "template")
	var stdout, stderr bytes.Buffer
	env := cli.Env{Stdout: &stdout, Stderr: &stderr, Go: toolchain.Go{}, Jimu: create.Jimu{Replace: repo}}
	if code := env.Run([]string{"new", "--dir", dir, "--with", strings.Join(skeleton.Names(), ","), "github.com/go-jimu/template"}); code != cli.ExitOK {
		t.Fatalf("jimu new exit = %d\nstderr:\n%s", code, stderr.String())
	}
	return dir
}

type listedModule struct {
	Path, Version, GoVersion string
}

func jimuModules(t *testing.T, repo string) []listedModule {
	t.Helper()
	f, err := modfile.ParseLax("go.mod", readFile(t, filepath.Join(repo, "go.mod")), nil)
	if err != nil {
		t.Fatal(err)
	}
	args := []string{"list", "-m", "-json", "-mod=readonly", jimuModule}
	for _, r := range f.Require {
		args = append(args, r.Mod.Path)
	}
	dec := json.NewDecoder(bytes.NewReader(goCmd(t, repo, args...)))
	var mods []listedModule
	for {
		var m listedModule
		if err := dec.Decode(&m); errors.Is(err, io.EOF) {
			return mods
		} else if err != nil {
			t.Fatal(err)
		}
		mods = append(mods, m)
	}
}

func goCmd(t *testing.T, dir string, args ...string) []byte {
	t.Helper()
	cmd := exec.CommandContext(t.Context(), "go", args...)
	cmd.Dir = dir
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("go %s in %s: %v\n%s", strings.Join(args, " "), dir, err, stderr.String())
	}
	return out
}

func readFile(t *testing.T, path string) []byte {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return data
}

func copyTree(t *testing.T, from, to string) {
	t.Helper()
	err := filepath.WalkDir(from, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(from, path)
		if err != nil {
			return err
		}
		if d.IsDir() {
			if d.Name() == ".git" {
				return filepath.SkipDir
			}
			return os.MkdirAll(filepath.Join(to, rel), 0o755)
		}
		if !d.Type().IsRegular() {
			return nil
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		return os.WriteFile(filepath.Join(to, rel), data, 0o644)
	})
	if err != nil {
		t.Fatal(err)
	}
}
