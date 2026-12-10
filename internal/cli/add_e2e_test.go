package cli_test

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"

	"github.com/go-jimu/jimu/internal/add"
	"github.com/go-jimu/jimu/internal/cli"
	"github.com/go-jimu/jimu/internal/contract"
	"github.com/go-jimu/jimu/internal/create"
	"github.com/go-jimu/jimu/internal/project"
	"github.com/go-jimu/jimu/internal/skeleton"
	"github.com/go-jimu/jimu/internal/toolchain"
)

// A context with a local proto and one bound to the test IDL module, added to a service with every capability on each database, build, vet and pass jimu lint; set JIMU_E2E=1 to run it (network and buf).
func TestAddedContextsPassTheServiceGates(t *testing.T) {
	requireE2E(t)
	t.Parallel()
	for _, database := range project.Databases {
		t.Run(string(database), func(t *testing.T) {
			t.Parallel()
			addContexts(t, database)
		})
	}
}

func addContexts(t *testing.T, database project.Database) {
	repo := jimuRepo(t)
	idl := filepath.Join(repo, "internal", "contract", "testdata", "idl")
	dir := newService(t, "example.com/acme/shop", database, skeleton.Names())
	env := cli.Env{
		Go:    toolchain.Go{},
		Jimu:  create.Jimu{Replace: repo},
		Tools: add.Tools{Git: toolchain.Git{}, Buf: toolchain.Buf{}, Go: toolchain.Go{}, Contract: contract.Load},
		Dir:   dir,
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

	if err := os.WriteFile(filepath.Join(dir, "cmd", "server", "broken.go"), []byte("package main\n\nvar _ = undefined\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	commitAll(t, dir, "an entry that does not build")
	jimu(cli.ExitFailure, "add", "context", "order")
	if status := run(t, dir, "git", "status", "--porcelain", "--untracked-files=all", "--ignored"); len(status) != 0 {
		t.Fatalf("after a failed build, git status = %q, want a clean tree", status)
	}
	run(t, dir, "git", "rm", "-q", "cmd/server/broken.go")
	commitAll(t, dir, "fix the entry")
	run(t, dir, "git", "update-ref", "refs/remotes/origin/main", "HEAD")

	jimu(cli.ExitOK, "add", "context", "order")
	commitAll(t, dir, "add order")

	run(t, dir, "go", "mod", "edit", "-require=example.com/idl@v0.0.0", "-replace=example.com/idl="+idl)
	run(t, dir, "go", "get", "example.com/idl/gen/billing/v1")
	commitAll(t, dir, "require the IDL module")
	jimu(cli.ExitUsage, "add", "context", "legacy", "--contract", "example.com/idl/gen/legacy/v1")
	jimu(cli.ExitOK, "add", "context", "billing", "--contract", "example.com/idl/gen/billing/v1", "--service", "InvoiceService")

	checkService(t, dir)
}

// Each capability added to a service without capabilities on each database, then its context's guide asked for again, leaves a service that builds, vets and passes jimu lint; set JIMU_E2E=1 to run it (network and buf).
func TestAddedCapabilitiesPassTheServiceGates(t *testing.T) {
	requireE2E(t)
	t.Parallel()
	for _, database := range project.Databases {
		t.Run(string(database), func(t *testing.T) {
			t.Parallel()
			addCapabilities(t, database)
		})
	}
}

func addCapabilities(t *testing.T, database project.Database) {
	dir := newService(t, "example.com/acme/shop", database, nil)
	env := cli.Env{
		Go:    toolchain.Go{},
		Jimu:  create.Jimu{Replace: jimuRepo(t)},
		Tools: add.Tools{Git: toolchain.Git{}, Buf: toolchain.Buf{}, Go: toolchain.Go{}, Contract: contract.Load},
		Dir:   dir,
	}
	jimu := func(args ...string) {
		t.Helper()
		var stdout, stderr bytes.Buffer
		env.Stdout, env.Stderr = &stdout, &stderr
		if code := env.Run(args); code != cli.ExitOK {
			t.Fatalf("jimu %v exit = %d\nstdout:\n%s\nstderr:\n%s", args, code, stdout.String(), stderr.String())
		}
		t.Logf("jimu %v:\n%s%s", args, stdout.String(), stderr.String())
	}

	jimu("add", "context", "order")
	commitAll(t, dir, "add order")
	for _, capability := range []string{"messaging", "idempotency", "tasks", "outbox"} {
		jimu("add", "capability", capability, "--context", "order")
		if status := run(t, dir, "git", "status", "--porcelain"); len(status) > 0 {
			commitAll(t, dir, "add "+capability)
		}
	}
	if status := run(t, dir, "git", "status", "--porcelain", "internal/business"); len(status) != 0 {
		t.Fatalf("add capability changed the context: %s", status)
	}

	checkService(t, dir)
}
