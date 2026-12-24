package add_test

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/go-jimu/jimu/internal/add"
	"github.com/go-jimu/jimu/internal/contract"
	"github.com/go-jimu/jimu/internal/create"
	"github.com/go-jimu/jimu/internal/project"
	"github.com/go-jimu/jimu/internal/toolchain"
	"github.com/go-jimu/jimu/internal/usage"
)

type fakeGit struct {
	changed []string
	err     error
}

func (g fakeGit) Changed(context.Context, string, ...string) ([]string, error) {
	return g.changed, g.err
}

type fakeBuf struct {
	version string
	err     error
}

func (b fakeBuf) Version(context.Context, string) (string, error) { return b.version, b.err }

// Generate writes what buf would, so a rollback has generated files to remove.
func (fakeBuf) Generate(_ context.Context, dir, path string) error {
	name := filepath.Join(dir, "gen", filepath.Base(path), "private", "v1", "api.pb.go")
	if err := os.MkdirAll(filepath.Dir(name), 0o755); err != nil {
		return err
	}
	return os.WriteFile(name, []byte("package v1\n"), 0o600)
}

type fakeGo struct {
	buildErr error
	gets     []string
	builds   []string
}

// Get changes go.mod and creates go.sum, as go get does.
func (g *fakeGo) Get(_ context.Context, dir string, queries ...string) error {
	g.gets = append(g.gets, queries...)
	gomod := filepath.Join(dir, "go.mod")
	data, err := os.ReadFile(gomod)
	if err != nil {
		return err
	}
	if err := os.WriteFile(gomod, append(data, "\nrequire github.com/google/uuid v1.6.0\n"...), 0o600); err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(dir, "go.sum"), []byte("github.com/google/uuid v1.6.0 h1:x\n"), 0o600)
}

func (g *fakeGo) BuildPackages(_ context.Context, _ string, patterns ...string) error {
	g.builds = append(g.builds, patterns...)
	return g.buildErr
}

func tools(gotool *fakeGo) add.Tools {
	return add.Tools{
		Git: fakeGit{},
		Buf: fakeBuf{version: "1.67.0"},
		Go:  gotool,
		Contract: func(context.Context, contract.Request) (contract.Contract, error) {
			return billing, nil
		},
	}
}

// billing is what contract.Load returns for InvoiceService of the test IDL module.
var billing = contract.Contract{
	Connect:      "example.com/idl/gen/billing/v1/billingv1connect",
	ConnectAlias: "billingv1connect",
	Service:      "InvoiceService",
	Imports: []contract.Import{
		{Alias: "connect", Path: "connectrpc.com/connect/v2"},
		{Alias: "context", Path: "context"},
		{Alias: "billingv1", Path: "example.com/idl/gen/billing/v1"},
		{Alias: "billingv1connect", Path: "example.com/idl/gen/billing/v1/billingv1connect"},
		{Alias: "commonv1", Path: "example.com/idl/gen/common/v1"},
	},
	Methods: []contract.Method{
		{
			Name:      "Get",
			Signature: "(ctx context.Context, request *commonv1.Ref) (*billingv1.Invoice, error)",
			Return:    `nil, connect.NewError(connect.CodeUnimplemented, "billing.v1.InvoiceService.Get is not implemented")`,
		},
		{
			Name:      "Watch",
			Signature: "(ctx context.Context, request *commonv1.Ref, stream billingv1connect.InvoiceServiceWatchServerStream) error",
			Return:    `connect.NewError(connect.CodeUnimplemented, "billing.v1.InvoiceService.Watch is not implemented")`,
		},
	},
}

// newService writes the base skeleton of new on MySQL into a temporary directory.
func newService(t *testing.T) string {
	t.Helper()
	return newServiceOn(t, project.MySQL)
}

// newServiceOn writes the base skeleton of new on database into a temporary directory.
func newServiceOn(t *testing.T, database project.Database) string {
	t.Helper()
	dir := filepath.Join(t.TempDir(), "shop")
	service, err := create.Plan(create.Request{Module: "example.com/acme/shop", Dir: dir, Database: string(database), Jimu: create.Jimu{Version: "v0.1.0"}})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := service.Plan.Apply(dir); err != nil {
		t.Fatal(err)
	}
	return dir
}

func write(t *testing.T, dir, name, data string) {
	t.Helper()
	path := filepath.Join(dir, filepath.FromSlash(name))
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(data), 0o600); err != nil {
		t.Fatal(err)
	}
}

func snapshot(t *testing.T, root string) map[string]string {
	t.Helper()
	tree := map[string]string{}
	err := filepath.WalkDir(root, func(name string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(root, name)
		if d.IsDir() {
			tree[rel] = "/"
			return nil
		}
		data, err := os.ReadFile(name)
		tree[rel] = string(data)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return tree
}

// A failed build leaves the service byte-identical: created files and generated code removed, main.go, schema.sql, go.mod and go.sum restored.
func TestWriteRestoresTheServiceWhenTheBuildFails(t *testing.T) {
	dir := newService(t)
	before := snapshot(t, dir)
	gotool := &fakeGo{buildErr: errors.New("go build: undefined: order.Module")}
	c, err := add.Plan(context.Background(), add.Request{Dir: dir, Name: "order"}, tools(gotool))
	if err != nil {
		t.Fatal(err)
	}

	err = add.Write(context.Background(), c, tools(gotool))

	if err == nil || !strings.Contains(err.Error(), "undefined: order.Module") {
		t.Fatalf("Write() error = %v, want the build failure", err)
	}
	if len(gotool.gets) == 0 {
		t.Fatal("Write() ran no go get, so the test did not change go.mod")
	}
	after := snapshot(t, dir)
	for name, data := range before {
		if after[name] != data {
			t.Errorf("%s differs after rollback", name)
		}
	}
	for name := range after {
		if _, ok := before[name]; !ok {
			t.Errorf("%s remains after rollback", name)
		}
	}
}

// Write builds only the entry and the new context.
func TestWriteBuildsTheEntryAndTheContext(t *testing.T) {
	dir := newService(t)
	gotool := &fakeGo{}
	c, err := add.Plan(context.Background(), add.Request{Dir: dir, Name: "order"}, tools(gotool))
	if err != nil {
		t.Fatal(err)
	}
	if err := add.Write(context.Background(), c, tools(gotool)); err != nil {
		t.Fatal(err)
	}
	if got := strings.Join(gotool.builds, " "); got != "./cmd/server ./internal/business/order/..." {
		t.Fatalf("built %s, want the entry and the context", got)
	}
	main, err := os.ReadFile(filepath.Join(dir, "cmd", "server", "main.go"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(main), "\t\torder.Module,\n\t\truntime.Lifecycle,") || !strings.Contains(string(main), `"example.com/acme/shop/internal/business/order"`) {
		t.Fatalf("main.go does not list order.Module before runtime.Lifecycle:\n%s", main)
	}
}

func TestPlanRefuses(t *testing.T) {
	for name, tc := range map[string]struct {
		req     add.Request
		prepare func(t *testing.T, dir string)
		tools   func(add.Tools) add.Tools
		want    string
	}{
		"name that is not a lowercase word": {req: add.Request{Name: "Order"}, want: "lowercase word"},
		"Go keyword":                        {req: add.Request{Name: "type"}, want: "Go keyword"},
		"taken context": {
			req: add.Request{Name: "order"}, want: "internal/business/order exists",
			prepare: func(t *testing.T, dir string) { write(t, dir, "internal/business/order/order.go", "package order\n") },
		},
		"table already in schema.sql": {
			req: add.Request{Name: "order"}, want: "already creates the table order",
			prepare: func(t *testing.T, dir string) {
				write(t, dir, "migrations/mysql/schema.sql", "CREATE TABLE `order` (id int);\n")
			},
		},
		"no schema.sql of the service's database": {
			req: add.Request{Name: "order"}, want: "migrations/mysql/schema.sql does not exist; the service runs on MySQL",
			prepare: func(t *testing.T, dir string) {
				if err := os.Remove(filepath.Join(dir, "migrations", "mysql", "schema.sql")); err != nil {
					t.Fatal(err)
				}
			},
		},
		"no one database": {
			req: add.Request{Name: "order"}, want: "go.mod requires the contrib transaction adapters of MySQL and PostgreSQL, and migrations/ holds mysql; a service has one transactional database, so require one adapter, github.com/go-jimu/contrib/transaction/mysql for MySQL",
			prepare: func(t *testing.T, dir string) {
				appendTo(t, dir, "go.mod", "\nrequire github.com/go-jimu/contrib/transaction/pgx v1.0.0\n")
			},
		},
		"uncommitted changes": {
			req: add.Request{Name: "order"}, want: "commit or stash",
			tools: func(t add.Tools) add.Tools { t.Git = fakeGit{changed: []string{" M go.mod"}}; return t },
		},
		"not a git repository": {
			req: add.Request{Name: "order"}, want: "git init",
			tools: func(t add.Tools) add.Tools { t.Git = fakeGit{err: toolchain.ErrNotRepository}; return t },
		},
		"buf missing": {
			req: add.Request{Name: "order"}, want: "go install github.com/bufbuild/buf/cmd/buf@v1.67.0",
			tools: func(t add.Tools) add.Tools { t.Buf = fakeBuf{err: toolchain.ErrMissing}; return t },
		},
		"buf older than BUF_VERSION": {
			req: add.Request{Name: "order"}, want: "older than BUF_VERSION v1.67.0",
			tools: func(t add.Tools) add.Tools { t.Buf = fakeBuf{version: "1.50.0"}; return t },
		},
		"buf older than a BUF_VERSION set with :=": {
			req: add.Request{Name: "order"}, want: "older than BUF_VERSION v1.70.0",
			prepare: func(t *testing.T, dir string) { write(t, dir, "Makefile", "BUF_VERSION := v1.70.0\n") },
		},
		"buf.gen.yaml that cleans its outputs": {
			req: add.Request{Name: "order"}, want: "clean: true",
			prepare: func(t *testing.T, dir string) {
				write(t, dir, "buf.gen.yaml", "version: v2\nclean: true\nplugins:\n  - local: protoc-gen-go\n    out: gen\n")
			},
		},
		"several entries without --cmd": {
			req: add.Request{Name: "order"}, want: "--cmd",
			prepare: func(t *testing.T, dir string) { write(t, dir, "cmd/worker/main.go", "package main\n") },
		},
		"unknown --cmd": {req: add.Request{Name: "order", Cmd: "worker"}, want: "cmd/worker holds no Go files"},
		"contract the caller must fix": {
			req: add.Request{Name: "order", Contract: "example.com/idl/gen/billing/v1"}, want: "--service",
			tools: func(t add.Tools) add.Tools {
				t.Contract = func(context.Context, contract.Request) (contract.Contract, error) {
					return contract.Contract{}, usage.New("pick one with --service")
				}
				return t
			},
		},
	} {
		t.Run(name, func(t *testing.T) {
			dir := newService(t)
			if tc.prepare != nil {
				tc.prepare(t, dir)
			}
			fakes := tools(&fakeGo{})
			if tc.tools != nil {
				fakes = tc.tools(fakes)
			}
			tc.req.Dir = dir
			_, err := add.Plan(context.Background(), tc.req, fakes)
			if !errors.Is(err, usage.ErrUsage) {
				t.Fatalf("Plan() error = %v, want %v", err, usage.ErrUsage)
			}
			if !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("Plan() error = %q, want it to mention %q", err, tc.want)
			}
		})
	}
}

// --cmd picks among several entries, and the schema is the one of the service's database.
func TestPlanUsesTheEntryNamedAndTheServiceDatabase(t *testing.T) {
	dir := newServiceOn(t, project.PostgreSQL)
	write(t, dir, "cmd/worker/main.go", "package main\n")
	write(t, dir, "migrations/reports/schema.sql", "-- reports\n")

	c, err := add.Plan(context.Background(), add.Request{Dir: dir, Name: "order", Cmd: "server"}, tools(&fakeGo{}))
	if err != nil {
		t.Fatal(err)
	}
	if got := strings.Join(c.Modified(), " "); got != "cmd/server/main.go migrations/postgresql/schema.sql go.mod go.sum" {
		t.Fatalf("Modified() = %s", got)
	}
}

// The table add appends to schema.sql also arrives in a new patch headed by Intent, Compatibility and Reversal, in the SQL of the service's database.
func TestPlanCreatesTheTableInANewPatch(t *testing.T) {
	for database, table := range map[project.Database]string{project.MySQL: "`order`", project.PostgreSQL: `"order"`} {
		t.Run(string(database), func(t *testing.T) {
			dir := newServiceOn(t, database)

			c, err := add.Plan(context.Background(), add.Request{Dir: dir, Name: "order"}, tools(&fakeGo{}))
			if err != nil {
				t.Fatal(err)
			}
			patch := created(t, c, "migrations/"+string(database)+"/patches/0001_create_order.sql")
			lines := strings.SplitN(patch, "\n", 4)
			for i, header := range []string{"-- Intent: ", "-- Compatibility: ", "-- Reversal: DROP TABLE " + table + ";"} {
				if !strings.HasPrefix(lines[i], header) {
					t.Errorf("patch line %d = %q, want it to start with %q", i+1, lines[i], header)
				}
			}
			if !strings.Contains(lines[3], "CREATE TABLE "+table+" (") {
				t.Errorf("patch does not create the order table:\n%s", patch)
			}
		})
	}
}

// A table that schema.sql of a PostgreSQL service already creates, quoted or not, stops add.
func TestPlanRefusesATableThePostgreSQLSchemaHas(t *testing.T) {
	for _, statement := range []string{`CREATE TABLE "order" (id TEXT);`, `CREATE TABLE order (id TEXT);`} {
		dir := newServiceOn(t, project.PostgreSQL)
		appendTo(t, dir, "migrations/postgresql/schema.sql", "\n"+statement+"\n")
		_, err := add.Plan(context.Background(), add.Request{Dir: dir, Name: "order"}, tools(&fakeGo{}))
		if !errors.Is(err, usage.ErrUsage) || !strings.Contains(err.Error(), "already creates the table order") {
			t.Errorf("%s: Plan() error = %v, want a usage error naming the table", statement, err)
		}
	}
}

// The patch takes the number after the highest one in patches/, so it never replaces an existing patch.
func TestPlanNumbersThePatchAfterTheExistingOnes(t *testing.T) {
	dir := newService(t)
	write(t, dir, "migrations/mysql/patches/0001_create_user.sql", "-- Intent: x\n")
	write(t, dir, "migrations/mysql/patches/0007_add_email.sql", "-- Intent: y\n")
	write(t, dir, "migrations/mysql/patches/notes.txt", "9999\n")

	c, err := add.Plan(context.Background(), add.Request{Dir: dir, Name: "order"}, tools(&fakeGo{}))
	if err != nil {
		t.Fatal(err)
	}
	created(t, c, "migrations/mysql/patches/0008_create_order.sql")
}

func created(t *testing.T, c add.Context, name string) string {
	t.Helper()
	for _, f := range c.Plan.Files {
		if f.Path == name {
			return string(f.Data)
		}
	}
	t.Fatalf("plan creates no %s; it creates %s", name, strings.Join(c.Plan.Paths(), ", "))
	return ""
}

// A context named like an identifier of main.go is imported under another name.
func TestPlanAliasesAContextNamedLikeAnEntryIdentifier(t *testing.T) {
	dir := newService(t)

	c, err := add.Plan(context.Background(), add.Request{Dir: dir, Name: "database"}, tools(&fakeGo{}))
	if err != nil {
		t.Fatal(err)
	}
	main := string(c.Plan.Edits[0].Data)
	if !strings.Contains(main, `businessdatabase "example.com/acme/shop/internal/business/database"`) ||
		!strings.Contains(main, "\t\tbusinessdatabase.Module,\n\t\truntime.Lifecycle,") {
		t.Fatalf("main.go does not import the context under its own name:\n%s", main)
	}
}

// The connect module the service requires directly is the runtime a contract must match, not an indirect one.
func TestPlanMatchesContractsToTheDirectConnectRequirement(t *testing.T) {
	dir := newService(t)
	gomod, err := os.ReadFile(filepath.Join(dir, "go.mod"))
	if err != nil {
		t.Fatal(err)
	}
	write(t, dir, "go.mod", string(gomod)+"\nrequire connectrpc.com/connect v1.19.1 // indirect\n")
	var runtime string
	fakes := tools(&fakeGo{})
	fakes.Contract = func(_ context.Context, req contract.Request) (contract.Contract, error) {
		runtime = req.Runtime
		return billing, nil
	}

	if _, err := add.Plan(context.Background(), add.Request{Dir: dir, Name: "billing", Contract: "example.com/idl/gen/billing/v1"}, fakes); err != nil {
		t.Fatal(err)
	}
	if runtime != "connectrpc.com/connect/v2" {
		t.Fatalf("runtime = %q, want connectrpc.com/connect/v2", runtime)
	}
}
