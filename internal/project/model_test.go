package project_test

import (
	"path/filepath"
	"slices"
	"testing"

	"github.com/go-jimu/jimu/internal/project"
)

func TestLoadRecognisesContractsFromGeneratedCode(t *testing.T) {
	p := load(t, "./internal/business/...")
	const gen = "example.com/svc/gen/"
	tests := []struct {
		path string
		want project.Contract
		ok   bool
	}{
		{gen + "order/private/v1", project.Contract{ProtoPackage: "order.private.v1", Context: "order", Audience: project.AudiencePrivate, RPC: true}, true},
		{gen + "order/private/v1/orderv1connect", project.Contract{ProtoPackage: "order.private.v1", Context: "order", Audience: project.AudiencePrivate, RPC: true}, true},
		{gen + "order/public/v1", project.Contract{ProtoPackage: "order.public.v1", Context: "order", Audience: project.AudiencePublic, RPC: true}, true},
		{gen + "order/integration/v1", project.Contract{ProtoPackage: "order.integration.v1", Context: "order", Audience: project.AudienceIntegration}, true},
		{gen + "order/task/v1", project.Contract{ProtoPackage: "order.task.v1", Context: "order", Audience: project.AudienceTask}, true},
		{gen + "legacy/v1", project.Contract{ProtoPackage: "legacy.v1"}, true},
		{gen + "google/type", project.Contract{}, false},
		{"github.com/go-jimu/components/transaction", project.Contract{}, false},
	}
	for _, tt := range tests {
		got, ok := p.Model.Contract(tt.path)
		if ok != tt.ok {
			t.Errorf("Contract(%q) ok = %v, want %v", tt.path, ok, tt.ok)
			continue
		}
		if got != tt.want {
			t.Errorf("Contract(%q) = %+v, want %+v", tt.path, got, tt.want)
		}
	}
}

func TestLoadDescribesTheService(t *testing.T) {
	p := load(t, "./...")
	if p.Model.Module != "example.com/svc" {
		t.Errorf("Module = %q, want example.com/svc", p.Model.Module)
	}
	if want, _ := filepath.Abs("testdata/svc"); p.Model.Root != want {
		t.Errorf("Root = %q, want %q", p.Model.Root, want)
	}
	for _, c := range []project.Capability{project.CapTransaction, project.CapOutbox, project.CapEvent} {
		if !p.Model.Has(c) {
			t.Errorf("Has(%s) = false, want true", c)
		}
	}
	for _, c := range []project.Capability{project.CapTasks, project.CapMessaging} {
		if p.Model.Has(c) {
			t.Errorf("Has(%s) = true, want false", c)
		}
	}
	if !p.Model.Uses("transaction.Transactor") || p.Model.Uses("task.Enqueuer") {
		t.Errorf("Uses reports symbols by the packages the service imports")
	}
	if _, ok := p.Model.Contract("example.com/svc/gen/billing/task/v1"); !ok {
		t.Errorf("a full load recognises contracts among its own packages")
	}
	if got := p.Model.ModuleOf("github.com/go-jimu/components/transaction"); got != "github.com/go-jimu/components" {
		t.Errorf("ModuleOf(components/transaction) = %q, want github.com/go-jimu/components", got)
	}
	if got, want := p.Model.Artifacts.BusinessDirs["order"], []string{"internal/business/order/application", "internal/business/order/transport/connectrpc"}; !slices.Equal(got, want) {
		t.Errorf("BusinessDirs[order] = %q, want %q", got, want)
	}
	if partial := load(t, "./internal/business/order/application"); !slices.Equal(partial.Model.Artifacts.BusinessDirs["order"], p.Model.Artifacts.BusinessDirs["order"]) {
		t.Errorf("a partial load sees BusinessDirs %q, want every directory of the context", partial.Model.Artifacts.BusinessDirs)
	}
	if got := p.Model.ModuleOf("context"); got != "" {
		t.Errorf("ModuleOf(context) = %q, want none for the standard library", got)
	}
}

func TestLoadAnalysesEachFileOnce(t *testing.T) {
	p := load(t, "./...")
	units := map[string]string{}
	for _, pkg := range p.Packages {
		for _, file := range pkg.CompiledGoFiles {
			if prev, dup := units[file]; dup {
				t.Errorf("%s is in two analysis units: %s and %s", file, prev, pkg.ID)
			}
			units[file] = pkg.ID
		}
	}
	if len(units) == 0 {
		t.Fatal("Load returned no files")
	}
}

func load(t *testing.T, patterns ...string) *project.Project {
	t.Helper()
	dir, err := filepath.Abs("testdata/svc")
	if err != nil {
		t.Fatal(err)
	}
	p, err := project.Load(t.Context(), project.Config{Dir: dir, Patterns: patterns, Mode: project.ModeSyntax})
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	return p
}
