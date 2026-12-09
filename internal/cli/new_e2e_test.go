package cli_test

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/go-jimu/jimu/internal/cli"
	"github.com/go-jimu/jimu/internal/create"
	"github.com/go-jimu/jimu/internal/toolchain"
)

// A new service passes its own make verify and make integration; set JIMU_E2E=1 to run it (network and Docker).
func TestNewServicePassesItsOwnGates(t *testing.T) {
	if os.Getenv("JIMU_E2E") != "1" {
		t.Skip("set JIMU_E2E=1 to run the end-to-end test; make e2e does")
	}
	repo, err := filepath.Abs("../..")
	if err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(t.TempDir(), "order")
	var stdout, stderr bytes.Buffer
	env := cli.Env{Stdout: &stdout, Stderr: &stderr, Go: toolchain.Go{}, Jimu: create.Jimu{Replace: repo}}

	if code := env.Run([]string{"new", "--dir", dir, "example.com/acme/order"}); code != cli.ExitOK {
		t.Fatalf("jimu new exit = %d\nstderr:\n%s", code, stderr.String())
	}

	for _, target := range []string{"verify", "integration"} {
		cmd := exec.CommandContext(t.Context(), "make", target)
		cmd.Dir = dir
		cmd.Env = append(os.Environ(), "GOWORK=off")
		output, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("make %s: %v\n%s", target, err, output)
		}
		t.Logf("make %s:\n%s", target, output)
	}
}
