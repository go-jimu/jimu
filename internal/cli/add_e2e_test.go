package cli_test

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/go-jimu/jimu/internal/add"
	"github.com/go-jimu/jimu/internal/cli"
	"github.com/go-jimu/jimu/internal/contract"
	"github.com/go-jimu/jimu/internal/create"
	"github.com/go-jimu/jimu/internal/toolchain"
)

// A context with a local proto and one bound to the test IDL module pass the service's make verify and make integration; set JIMU_E2E=1 to run it (network, buf and Docker).
func TestAddedContextsPassTheServiceGates(t *testing.T) {
	if os.Getenv("JIMU_E2E") != "1" {
		t.Skip("set JIMU_E2E=1 to run the end-to-end test; make e2e does")
	}
	repo, err := filepath.Abs("../..")
	if err != nil {
		t.Fatal(err)
	}
	idl := filepath.Join(repo, "internal", "contract", "testdata", "idl")
	dir := filepath.Join(t.TempDir(), "shop")
	env := cli.Env{
		Go:    toolchain.Go{},
		Jimu:  create.Jimu{Replace: repo},
		Tools: add.Tools{Git: toolchain.Git{}, Buf: toolchain.Buf{}, Go: toolchain.Go{}, Contract: contract.Load},
	}
	jimu := func(want int, args ...string) {
		t.Helper()
		var stdout, stderr bytes.Buffer
		env.Stdout, env.Stderr = &stdout, &stderr
		if code := env.Run(args); code != want {
			t.Fatalf("jimu %v exit = %d, want %d\nstdout:\n%s\nstderr:\n%s", args, code, want, stdout.String(), stderr.String())
		}
		t.Logf("jimu %v:\n%s%s", args, stdout.String(), stderr.String())
	}
	sh := func(name string, args ...string) {
		t.Helper()
		cmd := exec.CommandContext(t.Context(), name, args...)
		cmd.Dir = dir
		cmd.Env = append(os.Environ(), "GOWORK=off", "GIT_AUTHOR_NAME=jimu", "GIT_AUTHOR_EMAIL=jimu@example.com",
			"GIT_COMMITTER_NAME=jimu", "GIT_COMMITTER_EMAIL=jimu@example.com")
		output, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("%s %v: %v\n%s", name, args, err, output)
		}
	}
	commit := func(message string) {
		t.Helper()
		sh("git", "add", "-A")
		sh("git", "commit", "-q", "-m", message)
	}

	jimu(cli.ExitOK, "new", "--dir", dir, "example.com/acme/shop")
	sh("git", "init", "-q")
	if err := os.WriteFile(filepath.Join(dir, "cmd", "server", "broken.go"), []byte("package main\n\nvar _ = undefined\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	commit("new, with an entry that does not build")
	t.Chdir(dir)

	jimu(cli.ExitFailure, "add", "order")
	status, err := exec.CommandContext(t.Context(), "git", "status", "--porcelain", "--untracked-files=all", "--ignored").CombinedOutput()
	if err != nil || len(status) != 0 {
		t.Fatalf("after a failed build, git status = %q (%v), want a clean tree", status, err)
	}
	sh("git", "rm", "-q", "cmd/server/broken.go")
	commit("fix the entry")
	sh("git", "update-ref", "refs/remotes/origin/main", "HEAD")

	jimu(cli.ExitOK, "add", "order")
	commit("add order")

	sh("go", "mod", "edit", "-require=example.com/idl@v0.0.0", "-replace=example.com/idl="+idl)
	sh("go", "get", "example.com/idl/gen/billing/v1")
	commit("require the IDL module")
	jimu(cli.ExitUsage, "add", "legacy", "--contract", "example.com/idl/gen/legacy/v1")
	jimu(cli.ExitOK, "add", "billing", "--contract", "example.com/idl/gen/billing/v1", "--service", "InvoiceService")

	for _, command := range [][]string{
		{"go", "tool", "jimu", "lint", "./..."},
		{"make", "verify"},
		{"make", "integration"},
	} {
		cmd := exec.CommandContext(t.Context(), command[0], command[1:]...)
		cmd.Dir = dir
		cmd.Env = append(os.Environ(), "GOWORK=off", "GITHUB_BASE_REF=main", "SCHEMA_BASE=origin/main")
		output, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("%v: %v\n%s", command, err, output)
		}
		if command[1] == "tool" && !strings.Contains(string(output), " 0 errors, 0 warnings") {
			t.Fatalf("%v reports findings on the added contexts:\n%s", command, output)
		}
		t.Logf("%v:\n%s", command, output)
	}
}
