package cli_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/go-jimu/jimu/internal/cli"
	"github.com/go-jimu/jimu/internal/create"
)

type fakeGo struct {
	failTidy bool
	tidied   []string
}

func (g *fakeGo) ModTidy(_ context.Context, dir string) error {
	g.tidied = append(g.tidied, dir)
	if g.failTidy {
		return errors.New("go mod tidy: module example.com/missing: not found")
	}
	return nil
}

func (g *fakeGo) Build(context.Context, string) error { return nil }

func runNew(t *testing.T, gotool create.Go, args ...string) (int, string, string) {
	t.Helper()
	var stdout, stderr bytes.Buffer
	env := cli.Env{Stdout: &stdout, Stderr: &stderr, Go: gotool, Jimu: create.Jimu{Version: "v0.1.0"}}
	code := env.Run(append([]string{"new"}, args...))
	return code, stdout.String(), stderr.String()
}

func TestNewDryRunListsEveryFileAndWritesNothing(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "order")
	gotool := &fakeGo{}

	code, stdout, stderr := runNew(t, gotool, "--dry-run", "--dir", dir, "example.com/acme/order")

	if code != cli.ExitOK {
		t.Fatalf("exit = %d, stderr = %s", code, stderr)
	}
	for _, file := range []string{"go.mod", "cmd/server/main.go", "internal/pkg/runtime/module.go", "Makefile"} {
		if !strings.Contains(stdout, "  "+file+"\n") {
			t.Errorf("stdout lacks %s:\n%s", file, stdout)
		}
	}
	if _, err := os.Stat(dir); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("dry run created %s (stat error %v)", dir, err)
	}
	if len(gotool.tidied) != 0 {
		t.Fatalf("dry run ran go mod tidy in %v", gotool.tidied)
	}
}

func TestNewWritesTheServiceAndNamesTheNextSteps(t *testing.T) {
	root := t.TempDir()
	t.Chdir(root)
	gotool := &fakeGo{}

	code, stdout, stderr := runNew(t, gotool, "example.com/acme/order/v2", "--json")

	if code != cli.ExitOK {
		t.Fatalf("exit = %d, stderr = %s", code, stderr)
	}
	var result struct {
		Module string   `json:"module"`
		Dir    string   `json:"dir"`
		Files  []string `json:"files"`
		Next   []string `json:"next"`
	}
	if err := json.Unmarshal([]byte(stdout), &result); err != nil {
		t.Fatalf("stdout is not JSON: %v\n%s", err, stdout)
	}
	if result.Dir != "order" || result.Module != "example.com/acme/order/v2" {
		t.Fatalf("result = %+v, want module example.com/acme/order/v2 in order", result)
	}
	for _, file := range result.Files {
		if _, err := os.Stat(filepath.Join(root, "order", file)); err != nil {
			t.Errorf("listed file %s: %v", file, err)
		}
	}
	for _, file := range []string{"AGENTS.md", "CLAUDE.md"} {
		if slices.Contains(result.Files, file) {
			t.Errorf("generated %s; the service owns its agent instructions", file)
		}
	}
	if !slices.Contains(result.Next, "go tool jimu explain workflow") {
		t.Errorf("next = %q, want go tool jimu explain workflow among them", result.Next)
	}
	if !slices.Equal(gotool.tidied, []string{"order"}) {
		t.Errorf("go mod tidy ran in %q, want order", gotool.tidied)
	}
}

func TestNewRefusesAnExistingDirectory(t *testing.T) {
	dir := t.TempDir()

	code, stdout, stderr := runNew(t, &fakeGo{}, "--dir", dir, "example.com/acme/order")

	if code != cli.ExitUsage {
		t.Fatalf("exit = %d, want %d", code, cli.ExitUsage)
	}
	if stdout != "" || !strings.Contains(stderr, "--dir") {
		t.Fatalf("stdout = %q, stderr = %q, want the --dir remedy on stderr", stdout, stderr)
	}
	if entries, _ := os.ReadDir(dir); len(entries) != 0 {
		t.Fatalf("wrote %d entries into the existing directory", len(entries))
	}
}

func TestNewRemovesTheDirectoryWhenTidyFails(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "order")

	code, _, stderr := runNew(t, &fakeGo{failTidy: true}, "--dir", dir, "example.com/acme/order")

	if code != cli.ExitFailure {
		t.Fatalf("exit = %d, want %d", code, cli.ExitFailure)
	}
	if !strings.Contains(stderr, "example.com/missing: not found") {
		t.Errorf("stderr = %q, want the tidy failure", stderr)
	}
	if _, err := os.Stat(dir); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("%s remains after a failed tidy (stat error %v)", dir, err)
	}
}

func TestNewRejectsBadInput(t *testing.T) {
	tests := []struct {
		name string
		args []string
	}{
		{name: "no module", args: nil},
		{name: "invalid module path", args: []string{"Example.com/acme/order!"}},
		{name: "two modules", args: []string{"example.com/a", "example.com/b"}},
		{name: "unknown flag", args: []string{"--force", "example.com/a"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Chdir(t.TempDir())
			code, _, stderr := runNew(t, &fakeGo{}, tt.args...)
			if code != cli.ExitUsage || stderr == "" {
				t.Fatalf("exit = %d, stderr = %q, want %d with a diagnostic", code, stderr, cli.ExitUsage)
			}
		})
	}
}

func TestNewNeedsAReleasedJimuToPin(t *testing.T) {
	var stdout, stderr bytes.Buffer
	env := cli.Env{Stdout: &stdout, Stderr: &stderr, Go: &fakeGo{}}

	code := env.Run([]string{"new", "--dir", filepath.Join(t.TempDir(), "x"), "example.com/acme/order"})

	if code != cli.ExitUsage || !strings.Contains(stderr.String(), "go run github.com/go-jimu/jimu@latest new") {
		t.Fatalf("exit = %d, stderr = %q, want %d and the go run command", code, stderr.String(), cli.ExitUsage)
	}
}

func TestNewWithMessagingAddsOutbox(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "order")

	code, stdout, stderr := runNew(t, &fakeGo{}, "--dry-run", "--json", "--with", "messaging", "--dir", dir, "example.com/acme/order")

	if code != cli.ExitOK {
		t.Fatalf("exit = %d, stderr = %s", code, stderr)
	}
	var result struct {
		Capabilities []string `json:"capabilities"`
		Files        []string `json:"files"`
	}
	if err := json.Unmarshal([]byte(stdout), &result); err != nil {
		t.Fatalf("stdout is not JSON: %v\n%s", err, stdout)
	}
	if !slices.Equal(result.Capabilities, []string{"outbox", "messaging"}) {
		t.Errorf("capabilities = %q, want [outbox messaging]", result.Capabilities)
	}
	for _, file := range []string{"internal/pkg/runtime/outbox/outbox.go", "internal/pkg/runtime/messagebus/kafka.go"} {
		if !slices.Contains(result.Files, file) {
			t.Errorf("files lack %s", file)
		}
	}
	for _, file := range []string{"internal/pkg/runtime/idempotency/idempotency.go", "internal/pkg/runtime/task/task.go"} {
		if slices.Contains(result.Files, file) {
			t.Errorf("files hold %s, a capability not chosen", file)
		}
	}
}

func TestNewRejectsAnUnknownCapability(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "order")

	code, stdout, stderr := runNew(t, &fakeGo{}, "--with", "outbox,cache", "--dir", dir, "example.com/acme/order")

	if code != cli.ExitUsage {
		t.Fatalf("exit = %d, want %d", code, cli.ExitUsage)
	}
	if stdout != "" || !strings.Contains(stderr, `"cache"`) || !strings.Contains(stderr, "outbox, idempotency, messaging, tasks") {
		t.Fatalf("stdout = %q, stderr = %q, want the unknown name and the known capabilities on stderr", stdout, stderr)
	}
	if _, err := os.Stat(dir); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("created %s for a rejected request (stat error %v)", dir, err)
	}
}

func TestNewOnPostgreSQLRendersThatDatabase(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "order")

	code, stdout, stderr := runNew(t, &fakeGo{}, "--dry-run", "--json", "--database", "postgresql", "--dir", dir, "example.com/acme/order")

	if code != cli.ExitOK {
		t.Fatalf("exit = %d, stderr = %s", code, stderr)
	}
	var result struct {
		Database string   `json:"database"`
		Files    []string `json:"files"`
	}
	if err := json.Unmarshal([]byte(stdout), &result); err != nil {
		t.Fatalf("stdout is not JSON: %v\n%s", err, stdout)
	}
	if result.Database != "postgresql" {
		t.Errorf("database = %q, want postgresql", result.Database)
	}
	for _, file := range []string{"migrations/postgresql/schema.sql", "internal/pkg/runtime/database/postgrestest/postgrestest.go", "internal/pkg/runtime/module.go"} {
		if !slices.Contains(result.Files, file) {
			t.Errorf("files lack %s", file)
		}
	}
	for _, file := range []string{"migrations/mysql/schema.sql", "internal/pkg/runtime/database/mysqltest/mysqltest.go"} {
		if slices.Contains(result.Files, file) {
			t.Errorf("files hold %s, a MySQL file", file)
		}
	}
}

func TestNewRejectsAnUnknownDatabase(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "order")

	code, stdout, stderr := runNew(t, &fakeGo{}, "--database", "oracle", "--dir", dir, "example.com/acme/order")

	if code != cli.ExitUsage {
		t.Fatalf("exit = %d, want %d", code, cli.ExitUsage)
	}
	if stdout != "" || !strings.Contains(stderr, `"oracle"`) || !strings.Contains(stderr, "mysql, postgresql") {
		t.Fatalf("stdout = %q, stderr = %q, want the unknown name and the known databases on stderr", stdout, stderr)
	}
	if _, err := os.Stat(dir); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("created %s for a rejected request (stat error %v)", dir, err)
	}
}

func TestNewWithOwnerWritesCodeOwnersForTheGates(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "order")

	code, _, stderr := runNew(t, &fakeGo{}, "--owner", "@acme/platform", "--dir", dir, "example.com/acme/order")

	if code != cli.ExitOK {
		t.Fatalf("exit = %d, stderr = %s", code, stderr)
	}
	data, err := os.ReadFile(filepath.Join(dir, ".github", "CODEOWNERS"))
	if err != nil {
		t.Fatal(err)
	}
	for _, line := range []string{"/jimu.lint.json @acme/platform", "/Makefile @acme/platform", "/.github/ @acme/platform", "/migrations/ @acme/platform"} {
		if !strings.Contains(string(data), line+"\n") {
			t.Errorf("CODEOWNERS lacks %q:\n%s", line, data)
		}
	}
}

func TestNewWithoutOwnerWritesNoCodeOwners(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "order")

	code, _, stderr := runNew(t, &fakeGo{}, "--dir", dir, "example.com/acme/order")

	if code != cli.ExitOK {
		t.Fatalf("exit = %d, stderr = %s", code, stderr)
	}
	if _, err := os.Stat(filepath.Join(dir, ".github", "CODEOWNERS")); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("wrote CODEOWNERS without --owner (stat error %v)", err)
	}
}

func TestNewRejectsAnOwnerThatIsNoTeamOrUser(t *testing.T) {
	for _, owner := range []string{"acme/platform", "@acme/", "@-acme", "@acme/plat form", "@acme/platform/x", "dev@acme.com"} {
		t.Run(owner, func(t *testing.T) {
			dir := filepath.Join(t.TempDir(), "order")

			code, stdout, stderr := runNew(t, &fakeGo{}, "--owner", owner, "--dir", dir, "example.com/acme/order")

			if code != cli.ExitUsage || stdout != "" || !strings.Contains(stderr, "@org/team") {
				t.Fatalf("exit = %d, stdout = %q, stderr = %q, want %d and the accepted forms on stderr", code, stdout, stderr, cli.ExitUsage)
			}
			if _, err := os.Stat(dir); !errors.Is(err, os.ErrNotExist) {
				t.Fatalf("created %s for a rejected owner (stat error %v)", dir, err)
			}
		})
	}
}

func TestNewAcceptsAUserAsOwner(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "order")

	code, stdout, stderr := runNew(t, &fakeGo{}, "--dry-run", "--owner", "@octo-cat", "--dir", dir, "example.com/acme/order")

	if code != cli.ExitOK || !strings.Contains(stdout, "  .github/CODEOWNERS\n") {
		t.Fatalf("exit = %d, stdout = %q, stderr = %q, want .github/CODEOWNERS listed", code, stdout, stderr)
	}
}
