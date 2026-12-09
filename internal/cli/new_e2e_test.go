package cli_test

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/go-jimu/jimu/internal/cli"
	"github.com/go-jimu/jimu/internal/create"
	"github.com/go-jimu/jimu/internal/skeleton"
	"github.com/go-jimu/jimu/internal/toolchain"
)

// A new service with every capability combination passes its own make verify and make integration; set JIMU_E2E=1 to run it (network and Docker).
func TestNewServicePassesItsOwnGates(t *testing.T) {
	if os.Getenv("JIMU_E2E") != "1" {
		t.Skip("set JIMU_E2E=1 to run the end-to-end test; make e2e does")
	}
	repo, err := filepath.Abs("../..")
	if err != nil {
		t.Fatal(err)
	}
	for _, capabilities := range skeleton.Combinations() {
		t.Run(strings.Join(skeleton.Layers(capabilities), "+"), func(t *testing.T) {
			t.Parallel()
			dir := filepath.Join(t.TempDir(), "order")
			var stdout, stderr bytes.Buffer
			env := cli.Env{Stdout: &stdout, Stderr: &stderr, Go: toolchain.Go{}, Jimu: create.Jimu{Replace: repo}}

			args := []string{"new", "--dir", dir, "--with", strings.Join(capabilities, ","), "example.com/acme/order"}
			if code := env.Run(args); code != cli.ExitOK {
				t.Fatalf("jimu new exit = %d\nstderr:\n%s", code, stderr.String())
			}
			run(t, dir, "git", "init", "--quiet")
			run(t, dir, "git", "add", ".")
			run(t, dir, "git", "-c", "user.name=jimu", "-c", "user.email=jimu@example.com", "commit", "--quiet", "-m", "jimu new")
			run(t, dir, "git", "update-ref", "refs/remotes/origin/main", "HEAD")

			targets := []string{"verify", "integration"}
			if len(capabilities) == len(skeleton.Capabilities) {
				targets = slices.Concat(targets, []string{"vulncheck"})
			}
			for _, target := range targets {
				t.Logf("make %s:\n%s", target, run(t, dir, "make", target))
			}
		})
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
