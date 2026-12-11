package cli_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/go-jimu/jimu/internal/add"
	"github.com/go-jimu/jimu/internal/cli"
	"github.com/go-jimu/jimu/internal/contract"
	"github.com/go-jimu/jimu/internal/create"
)

type addFakes struct {
	changed  []string
	buildErr error
}

func (f *addFakes) Changed(context.Context, string, ...string) ([]string, error) {
	return f.changed, nil
}
func (*addFakes) Version(context.Context, string) (string, error)          { return "1.67.0", nil }
func (*addFakes) Generate(context.Context, string, string) error           { return nil }
func (*addFakes) Get(context.Context, string, ...string) error             { return nil }
func (f *addFakes) BuildPackages(context.Context, string, ...string) error { return f.buildErr }

// inService creates the base service in a temporary directory and makes it the working directory.
func inService(t *testing.T) string {
	t.Helper()
	dir := filepath.Join(t.TempDir(), "shop")
	service, err := create.Plan(create.Request{Module: "example.com/acme/shop", Dir: dir, Jimu: create.Jimu{Version: "v0.1.0"}})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := service.Plan.Apply(dir); err != nil {
		t.Fatal(err)
	}
	t.Chdir(dir)
	return dir
}

func runAdd(t *testing.T, fakes *addFakes, args ...string) (int, string, string) {
	t.Helper()
	var stdout, stderr bytes.Buffer
	env := cli.Env{Stdout: &stdout, Stderr: &stderr, Tools: add.Tools{
		Git: fakes, Buf: fakes, Go: fakes,
		Contract: func(context.Context, contract.Request) (contract.Contract, error) {
			return contract.Contract{}, errors.New("no contract in this test")
		},
	}}
	code := env.Run(append([]string{"add", "context"}, args...))
	return code, stdout.String(), stderr.String()
}

func TestAddDryRunListsEveryChangeAndWritesNothing(t *testing.T) {
	dir := inService(t)
	main, err := os.ReadFile(filepath.Join(dir, "cmd", "server", "main.go"))
	if err != nil {
		t.Fatal(err)
	}

	code, stdout, stderr := runAdd(t, &addFakes{}, "order", "--dry-run")

	if code != cli.ExitOK {
		t.Fatalf("exit = %d, stderr = %s", code, stderr)
	}
	for _, line := range []string{
		"  internal/business/order/order.go\n",
		"  proto/order/private/v1/order_api.proto\n",
		"  buf.yaml\n",
		"  gen/order/\n",
		"  cmd/server/main.go\n",
		"  migrations/mysql/schema.sql\n",
		"  go.mod\n",
		"  buf generate --path proto/order\n",
		"  go build ./cmd/server ./internal/business/order/...\n",
	} {
		if !strings.Contains(stdout, line) {
			t.Errorf("stdout lacks %q:\n%s", line, stdout)
		}
	}
	if _, err := os.Stat(filepath.Join(dir, "internal", "business", "order")); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("dry run created the context (stat error %v)", err)
	}
	if after, _ := os.ReadFile(filepath.Join(dir, "cmd", "server", "main.go")); !bytes.Equal(after, main) {
		t.Fatal("dry run changed main.go")
	}
}

func TestAddWritesTheContextAndNamesTheNextSteps(t *testing.T) {
	inService(t)

	code, stdout, stderr := runAdd(t, &addFakes{}, "--json", "order")

	if code != cli.ExitOK {
		t.Fatalf("exit = %d, stderr = %s", code, stderr)
	}
	var result struct {
		Created  []string `json:"created"`
		Modified []string `json:"modified"`
		Fill     []string `json:"fill"`
		Next     []string `json:"next"`
	}
	if err := json.Unmarshal([]byte(stdout), &result); err != nil {
		t.Fatalf("stdout is not JSON: %v\n%s", err, stdout)
	}
	for _, file := range result.Created {
		if _, err := os.Stat(strings.TrimSuffix(file, "/")); err != nil {
			t.Errorf("listed %s: %v", file, err)
		}
	}
	if len(result.Fill) == 0 || len(result.Next) != 1 || result.Next[0] != "make verify" {
		t.Fatalf("fill = %v, next = %v, want places to fill and make verify", result.Fill, result.Next)
	}
}

func TestAddExitCodes(t *testing.T) {
	for name, tc := range map[string]struct {
		fakes *addFakes
		args  []string
		want  int
	}{
		"no name":             {&addFakes{}, nil, cli.ExitUsage},
		"unknown flag":        {&addFakes{}, []string{"--force", "order"}, cli.ExitUsage},
		"--db":                {&addFakes{}, []string{"--db", "mysql", "order"}, cli.ExitUsage},
		"uncommitted changes": {&addFakes{changed: []string{" M go.mod"}}, []string{"order"}, cli.ExitUsage},
		"failed build":        {&addFakes{buildErr: errors.New("undefined: x")}, []string{"order"}, cli.ExitFailure},
	} {
		t.Run(name, func(t *testing.T) {
			inService(t)
			code, _, stderr := runAdd(t, tc.fakes, append([]string{"--json"}, tc.args...)...)
			var failure struct {
				Error string `json:"error"`
				Code  int    `json:"code"`
			}
			if err := json.Unmarshal([]byte(stderr), &failure); err != nil {
				t.Fatalf("stderr is not JSON: %v\n%s", err, stderr)
			}
			if code != tc.want || failure.Code != tc.want || failure.Error == "" {
				t.Fatalf("exit = %d, stderr = %s, want %d", code, stderr, tc.want)
			}
		})
	}
}

func runJimu(t *testing.T, fakes *addFakes, args ...string) (int, string, string) {
	t.Helper()
	var stdout, stderr bytes.Buffer
	env := cli.Env{Stdout: &stdout, Stderr: &stderr, Tools: add.Tools{Git: fakes, Buf: fakes, Go: fakes}}
	return env.Run(args), stdout.String(), stderr.String()
}

func TestAddNamesWhatItAddsFirst(t *testing.T) {
	inService(t)
	for _, args := range [][]string{{"add"}, {"add", "order"}, {"add", "--json", "order"}} {
		code, stdout, stderr := runJimu(t, &addFakes{}, args...)
		if code != cli.ExitUsage || stdout != "" || !strings.Contains(stderr, "jimu add context <name>") || !strings.Contains(stderr, "jimu add capability <capability>") {
			t.Errorf("jimu %v: exit = %d, stdout = %q, stderr = %q, want exit 2 and both forms of add", args, code, stdout, stderr)
		}
	}
}

func TestAddCapabilityAddsItOnceAndPrintsTheGuideEachTime(t *testing.T) {
	dir := inService(t)
	if code, _, stderr := runJimu(t, &addFakes{}, "add", "context", "order"); code != cli.ExitOK {
		t.Fatalf("add context: exit = %d, stderr = %s", code, stderr)
	}
	type result struct {
		Added    []string `json:"added"`
		Created  []string `json:"created"`
		Modified []string `json:"modified"`
		Guide    string   `json:"guide"`
		Next     []string `json:"next"`
	}
	run := func(args ...string) result {
		t.Helper()
		code, stdout, stderr := runJimu(t, &addFakes{}, append([]string{"add", "capability", "--json"}, args...)...)
		if code != cli.ExitOK {
			t.Fatalf("add capability %v: exit = %d, stderr = %s", args, code, stderr)
		}
		var r result
		if err := json.Unmarshal([]byte(stdout), &r); err != nil {
			t.Fatalf("stdout is not JSON: %v\n%s", err, stdout)
		}
		return r
	}

	dry := run("tasks", "--dry-run")
	if _, err := os.Stat(filepath.Join(dir, "internal", "pkg", "runtime", "task")); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("dry run created the package (stat error %v)", err)
	}
	first := run("tasks", "--context", "order")
	if strings.Join(first.Added, " ") != "tasks" || strings.Join(dry.Created, " ") != strings.Join(first.Created, " ") {
		t.Fatalf("added = %v, created = %v, dry run listed %v", first.Added, first.Created, dry.Created)
	}
	for _, file := range first.Created {
		if _, err := os.Stat(file); err != nil {
			t.Errorf("listed %s: %v", file, err)
		}
	}
	if !strings.Contains(first.Guide, "internal/business/order/transport/taskhandler") || len(first.Next) != 1 || first.Next[0] != "make verify" {
		t.Fatalf("guide = %q, next = %v, want the order context's guide and make verify", first.Guide, first.Next)
	}

	again := run("tasks", "--context", "order")
	if again.Added == nil || len(again.Added)+len(again.Created)+len(again.Modified)+len(again.Next) != 0 || again.Guide != first.Guide {
		t.Fatalf("a second run added %v, created %v, modified %v, next %v; want nothing but the same guide", again.Added, again.Created, again.Modified, again.Next)
	}
	code, stdout, _ := runJimu(t, &addFakes{}, "add", "capability", "tasks")
	if code != cli.ExitOK || !strings.Contains(stdout, "The service has tasks; nothing to add.") || !strings.Contains(stdout, "go tool jimu add capability tasks --context <name>") {
		t.Fatalf("exit = %d, stdout = %q, want the capability reported as present and the guide's command", code, stdout)
	}
}

func TestAddCapabilityExitCodes(t *testing.T) {
	for name, tc := range map[string]struct {
		fakes *addFakes
		args  []string
		want  int
	}{
		"no capability":       {&addFakes{}, nil, cli.ExitUsage},
		"unknown capability":  {&addFakes{}, []string{"cache"}, cli.ExitUsage},
		"--db":                {&addFakes{}, []string{"tasks", "--db", "mysql"}, cli.ExitUsage},
		"unknown context":     {&addFakes{}, []string{"tasks", "--context", "order"}, cli.ExitUsage},
		"uncommitted changes": {&addFakes{changed: []string{" M go.mod"}}, []string{"tasks"}, cli.ExitUsage},
		"failed build":        {&addFakes{buildErr: errors.New("undefined: x")}, []string{"tasks"}, cli.ExitFailure},
	} {
		t.Run(name, func(t *testing.T) {
			inService(t)
			code, _, stderr := runJimu(t, tc.fakes, append([]string{"add", "capability", "--json"}, tc.args...)...)
			var failure struct {
				Error string `json:"error"`
				Code  int    `json:"code"`
			}
			if err := json.Unmarshal([]byte(stderr), &failure); err != nil {
				t.Fatalf("stderr is not JSON: %v\n%s", err, stderr)
			}
			if code != tc.want || failure.Code != tc.want || failure.Error == "" {
				t.Fatalf("exit = %d, stderr = %s, want %d", code, stderr, tc.want)
			}
		})
	}
}
