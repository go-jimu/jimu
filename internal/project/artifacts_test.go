package project_test

import (
	"errors"
	"io/fs"
	"path/filepath"
	"slices"
	"testing"

	"github.com/go-jimu/jimu/internal/project"
)

func loadArtifacts(t *testing.T) *project.Model {
	t.Helper()
	dir, err := filepath.Abs("testdata/artifacts")
	if err != nil {
		t.Fatal(err)
	}
	p, err := project.Load(t.Context(), project.Config{Dir: dir, Patterns: []string{"./..."}, Mode: project.ModeSyntax})
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	return p.Model
}

func TestLoadReadsSchemaAndPatches(t *testing.T) {
	a := loadArtifacts(t).Artifacts
	if len(a.Schemas) != 1 || a.Schemas[0].Database != "mysql" || a.Schemas[0].Path != "migrations/mysql/schema.sql" || len(a.Schemas[0].Tables) != 1 {
		t.Fatalf("schemas = %+v", a.Schemas)
	}
	want := []project.Segment{{Line: 1, Intent: true, Compatibility: true, Reversal: true, Statements: 1}}
	if len(a.Patches) != 1 || a.Patches[0].Database != "mysql" || a.Patches[0].Path != "migrations/mysql/patches/2026-12.sql" || !slices.Equal(a.Patches[0].Segments, want) {
		t.Errorf("patches = %+v", a.Patches)
	}
}

func TestLoadReadsDefaultsPerEntry(t *testing.T) {
	a := loadArtifacts(t).Artifacts
	if len(a.Defaults) != 1 || a.Defaults[0].Entry != "server" || a.Defaults[0].Path != "configs/server/defaults.yml" || a.Defaults[0].Err != nil {
		t.Fatalf("defaults = %+v", a.Defaults)
	}
	c := a.Defaults[0]
	var sections []string
	for _, s := range c.Sections() {
		sections = append(sections, s.Value)
	}
	if !slices.Equal(sections, []string{"outbox", "kafka", "connect"}) || c.Sections()[1].Line != 3 {
		t.Errorf("sections = %+v", c.Sections())
	}
	timeout, ok := c.Lookup("kafka", "handler-timeout")
	if !ok || timeout.Line != 4 || timeout.Default() != "5s" {
		t.Errorf("kafka.handler-timeout = %+v %v, want line 4 defaulting to 5s", timeout, ok)
	}
	if addr, _ := c.Lookup("connect", "addr"); addr.Default() != ":8080" {
		t.Errorf("connect.addr default = %q, want :8080", addr.Default())
	}
	if lease, _ := c.Lookup("outbox", "lease"); lease.Default() != "1m" {
		t.Errorf("a plain value is its own default, got %q", lease.Default())
	}
	topics := c.Values("kafka", "topics")
	if len(topics) != 1 || topics[0].Value != "order.integration.v1.OrderPlaced" || topics[0].Line != 6 {
		t.Errorf("kafka.topics = %+v", topics)
	}
	if _, ok := c.Lookup("kafka", "missing"); ok {
		t.Error("Lookup found a key the file does not have")
	}
}

func TestLoadReadsLocalContracts(t *testing.T) {
	a := loadArtifacts(t).Artifacts
	if len(a.Protos) != 1 {
		t.Fatalf("protos = %+v, want only proto/order/public/v1/order.proto (nested modules are skipped)", a.Protos)
	}
	f := a.Protos[0]
	if f.Path != "proto/order/public/v1/order.proto" || f.Package != "order.public.v1" || f.PackageLine != 4 ||
		f.GoPackage != "example.com/artifacts/gen/order/public/v1;orderpublicv1" || f.GoPackageLine != 6 || f.Err != nil {
		t.Errorf("proto = %+v", f)
	}
	var fields []string
	for _, fd := range f.Fields {
		fields = append(fields, fd.Message+"."+fd.Name)
	}
	want := []string{"Order.id", "Order.quantities", "Order.Line.sku", "Order.account_id", "Order.lines", "Order.note"}
	if !slices.Equal(fields, want) {
		t.Errorf("fields = %q, want %q", fields, want)
	}
	if f.Fields[5].Line != 25 {
		t.Errorf("note line = %d, want 25", f.Fields[5].Line)
	}
	gen := []project.GenFile{{Path: "gen/order/public/v1/extra.go"}, {Path: "gen/order/public/v1/order.pb.go", Generated: true}}
	if !slices.Equal(a.Gen, gen) {
		t.Errorf("gen = %+v, want %+v", a.Gen, gen)
	}
	if a.BufYAML != "buf.yaml" || a.BufVersion != "v1.60.0" {
		t.Errorf("buf.yaml %q, BUF_VERSION %q", a.BufYAML, a.BufVersion)
	}
}

func TestLoadReadsGoModAndReadme(t *testing.T) {
	m := loadArtifacts(t)
	a := m.Artifacts
	if a.GoMod.Module != "example.com/artifacts" || a.GoMod.Go != "1.26.0" || !slices.Equal(a.GoMod.Requires, []project.Requirement{{Path: "example.com/idl", Version: "v1.2.3", Line: 5}}) {
		t.Errorf("go.mod = %+v", a.GoMod)
	}
	if a.Readme == nil || a.Readme.Path != "README.md" || !a.Readme.Headings["Shutdown"] || !a.Readme.Headings["Contracts and exposure"] || a.Readme.Headings["Nope"] {
		t.Errorf("readme = %+v", a.Readme)
	}
}

func TestLoadDetectsArtifactCapabilitiesAndOwners(t *testing.T) {
	m := loadArtifacts(t)
	for _, c := range []project.Capability{project.CapSchema, project.CapMySQL, project.CapLocalContracts} {
		if !m.Has(c) {
			t.Errorf("Has(%s) = false, want true", c)
		}
	}
	if !slices.Equal(m.Contexts(), []string{"order"}) || !slices.Equal(m.RuntimePackages(), []string{"outbox"}) {
		t.Errorf("contexts %q, pkg packages %q", m.Contexts(), m.RuntimePackages())
	}
	if got := m.PackageName("example.com/idl"); got != "idl" {
		t.Errorf("PackageName(example.com/idl) = %q", got)
	}
	if pos := m.Position("migrations/mysql/schema.sql", 2); pos.Filename != filepath.Join(m.Root, "migrations/mysql/schema.sql") || pos.Line != 2 {
		t.Errorf("Position = %+v", pos)
	}
}

func TestLoadAnalysesAMainPackageWithTestsOnce(t *testing.T) {
	dir, err := filepath.Abs("testdata/artifacts")
	if err != nil {
		t.Fatal(err)
	}
	p, err := project.Load(t.Context(), project.Config{Dir: dir, Patterns: []string{"./..."}, Mode: project.ModeSyntax})
	if err != nil {
		t.Fatal(err)
	}
	var units []string
	for _, pkg := range p.Packages {
		if pkg.PkgPath == "example.com/artifacts/cmd/server" {
			units = append(units, pkg.ID)
		}
	}
	if len(units) != 1 || len(p.Packages) == 0 {
		t.Errorf("cmd/server units = %q, want only its test variant", units)
	}
}

func TestParseProtoReportsUnterminatedComment(t *testing.T) {
	if f := project.ParseProto("x.proto", []byte("message A { /* open\n")); f.Err == nil {
		t.Error("an unterminated comment is a parse error")
	}
}

func TestBufVersionInAcceptsEveryAssignment(t *testing.T) {
	for _, makefile := range []string{"BUF_VERSION ?= v1.2.3\n", "BUF_VERSION := v1.2.3\n", "X = 1\nBUF_VERSION=v1.2.3\n"} {
		if got := project.BufVersionIn([]byte(makefile)); got != "v1.2.3" {
			t.Errorf("BufVersionIn(%q) = %q, want v1.2.3", makefile, got)
		}
	}
	if got := project.BufVersionIn([]byte("GOLANGCI_LINT_VERSION ?= v2\n")); got != "" {
		t.Errorf("BufVersionIn without BUF_VERSION = %q, want none", got)
	}
}

func TestReadGoModReportsAMissingFile(t *testing.T) {
	if _, err := project.ReadGoMod(t.TempDir()); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("ReadGoMod of an empty directory = %v, want fs.ErrNotExist", err)
	}
}
