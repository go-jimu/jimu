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
	code := env.Run(append([]string{"add"}, args...))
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
