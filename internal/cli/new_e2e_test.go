package cli_test

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/go-jimu/jimu/internal/cli"
	"github.com/go-jimu/jimu/internal/create"
	"github.com/go-jimu/jimu/internal/project"
	"github.com/go-jimu/jimu/internal/skeleton"
	"github.com/go-jimu/jimu/internal/toolchain"
)

// A new service without capabilities and one with every capability, on each database, build, vet and pass jimu lint; set JIMU_E2E=1 to run it (network).
func TestNewServicePassesItsOwnGates(t *testing.T) {
	requireE2E(t)
	for _, database := range project.Databases {
		for _, capabilities := range [][]string{nil, skeleton.Names()} {
			t.Run(string(database)+"/"+strings.Join(skeleton.Layers(capabilities), "+"), func(t *testing.T) {
				t.Parallel()
				checkService(t, newService(t, "example.com/acme/order", database, capabilities))
			})
		}
	}
}

func requireE2E(t *testing.T) {
	t.Helper()
	if os.Getenv("JIMU_E2E") == "" {
		t.Skip("set JIMU_E2E=1 to run the end-to-end test; make e2e does")
	}
}

func jimuRepo(t *testing.T) string {
	t.Helper()
	repo, err := filepath.Abs("../..")
	if err != nil {
		t.Fatal(err)
	}
	return repo
}

func newService(t *testing.T, module string, database project.Database, capabilities []string) string {
	t.Helper()
	return newServiceOn(t, filepath.Join(t.TempDir(), filepath.Base(module)), module, database, capabilities)
}

// newServiceIn creates the service on MySQL in dir.
func newServiceIn(t *testing.T, dir, module string, capabilities []string) string {
	t.Helper()
	return newServiceOn(t, dir, module, project.MySQL, capabilities)
}

func newServiceOn(t *testing.T, dir, module string, database project.Database, capabilities []string) string {
	t.Helper()
	var stdout, stderr bytes.Buffer
	env := cli.Env{Stdout: &stdout, Stderr: &stderr, Go: toolchain.Go{}, Jimu: create.Jimu{Replace: jimuRepo(t)}}
	args := []string{"new", "--dir", dir, "--database", string(database)}
	if len(capabilities) > 0 {
		args = append(args, "--with", strings.Join(capabilities, ","))
	}
	if code := env.Run(append(args, module)); code != cli.ExitOK {
		t.Fatalf("jimu new exit = %d\nstderr:\n%s", code, stderr.String())
	}
	run(t, dir, "git", "init", "--quiet")
	commitAll(t, dir, "jimu new")
	run(t, dir, "git", "update-ref", "refs/remotes/origin/main", "HEAD")
	return dir
}

func commitAll(t *testing.T, dir, message string) {
	t.Helper()
	run(t, dir, "git", "add", "-A")
	run(t, dir, "git", "-c", "user.name=jimu", "-c", "user.email=jimu@example.com", "commit", "--quiet", "-m", message)
}

func checkService(t *testing.T, dir string) {
	t.Helper()
	run(t, dir, "go", "build", "./...")
	run(t, dir, "go", "vet", "-tags", "integration", "./...")
	if output := run(t, dir, "go", "tool", "jimu", "lint", "./..."); !strings.Contains(string(output), " 0 errors, 0 warnings") {
		t.Fatalf("jimu lint reports findings on the service:\n%s", output)
	}
}

func run(t *testing.T, dir, name string, args ...string) []byte {
	t.Helper()
	cmd := exec.CommandContext(t.Context(), name, args...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "GOWORK=off", "GITHUB_BASE_REF=main", "SCHEMA_BASE=origin/main", "JIMU_CACHE=")
	output, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("%s %s: %v\n%s", name, strings.Join(args, " "), err, output)
	}
	return output
}
