package add_test

import (
	"bytes"
	"context"
	"errors"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/go-jimu/jimu/internal/add"
	"github.com/go-jimu/jimu/internal/create"
	"github.com/go-jimu/jimu/internal/explain"
	"github.com/go-jimu/jimu/internal/project"
	"github.com/go-jimu/jimu/internal/rules"
	"github.com/go-jimu/jimu/internal/skeleton"
	"github.com/go-jimu/jimu/internal/usage"
	"golang.org/x/tools/txtar"
)

// add capability plans exactly testdata/<database>/capability-<name>.txtar on each database, the patches, the edited files and the guide; the package it creates is the one new renders, which TestCapabilityCreatesThePackageNewRenders checks; run go test ./internal/add -update after an intended change.
func TestCapabilityMatchesGolden(t *testing.T) {
	for _, database := range project.Databases {
		t.Run(string(database), func(t *testing.T) {
			capabilityGoldens(t, database)
		})
	}
}

func capabilityGoldens(t *testing.T, database project.Database) {
	for _, name := range skeleton.Names() {
		t.Run(name, func(t *testing.T) {
			dir := newServiceOn(t, database)
			write(t, dir, "internal/business/order/order.go", "package order\n")
			c, err := add.PlanCapability(context.Background(), add.CapabilityRequest{Dir: dir, Capability: name, Context: "order"}, tools(&fakeGo{}))
			if err != nil {
				t.Fatal(err)
			}
			archive := &txtar.Archive{Comment: []byte(strings.Join([]string{
				"added: " + strings.Join(c.Added, " "),
				"get: " + strings.Join(c.Get, " "),
				"build: " + strings.Join(c.Build, " "),
				"fill: " + strings.Join(c.Fill, "; "),
				"",
			}, "\n"))}
			for _, f := range append(c.Plan.Files, c.Plan.Edits...) {
				if !strings.HasPrefix(f.Path, "internal/pkg/runtime/") {
					archive.Files = append(archive.Files, txtar.File{Name: f.Path, Data: f.Data})
				}
			}
			archive.Files = append(archive.Files, txtar.File{Name: "guide.md", Data: []byte(c.Guide)})
			got := txtar.Format(archive)

			golden := filepath.Join("testdata", string(database), "capability-"+name+".txtar")
			if *update {
				if err := writeGolden(golden, got); err != nil {
					t.Fatal(err)
				}
				return
			}
			want, err := os.ReadFile(golden)
			if err != nil {
				t.Fatal(err)
			}
			if !bytes.Equal(got, want) {
				t.Fatalf("add capability %s differs from %s; review the change, then rerun with -update to accept it", name, golden)
			}
		})
	}
}

func TestCapabilityCreatesThePackageNewRenders(t *testing.T) {
	for _, database := range project.Databases {
		for _, name := range skeleton.Names() {
			t.Run(string(database)+"/"+name, func(t *testing.T) {
				createsThePackageNewRenders(t, database, name)
			})
		}
	}
}

func createsThePackageNewRenders(t *testing.T, database project.Database, name string) {
	service, err := create.Plan(create.Request{Module: "example.com/acme/shop", Dir: filepath.Join(t.TempDir(), "shop"), Capabilities: []string{name}, Database: string(database), Jimu: create.Jimu{Version: "v0.1.0"}})
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]string{}
	for _, f := range service.Plan.Files {
		want[f.Path] = string(f.Data)
	}
	c, err := add.PlanCapability(context.Background(), add.CapabilityRequest{Dir: newServiceOn(t, database), Capability: name}, tools(&fakeGo{}))
	if err != nil {
		t.Fatal(err)
	}
	created := 0
	for _, f := range c.Plan.Files {
		if !strings.HasPrefix(f.Path, "internal/pkg/runtime/") {
			continue
		}
		created++
		if want[f.Path] != string(f.Data) {
			t.Errorf("%s differs from the file new --with %s renders", f.Path, name)
		}
	}
	if created == 0 {
		t.Fatal("add capability created no file under internal/pkg/runtime")
	}
}

func TestCapabilityAddsOnlyWhatTheServiceLacks(t *testing.T) {
	dir := newService(t)
	plan := func(req add.CapabilityRequest) add.Capability {
		t.Helper()
		req.Dir = dir
		c, err := add.PlanCapability(context.Background(), req, tools(&fakeGo{}))
		if err != nil {
			t.Fatal(err)
		}
		return c
	}

	messaging := plan(add.CapabilityRequest{Capability: "messaging"})
	if got := strings.Join(messaging.Added, " "); got != "outbox messaging" {
		t.Fatalf("messaging on a base service adds %q, want outbox messaging", got)
	}
	if err := add.WriteCapability(context.Background(), messaging, tools(&fakeGo{})); err != nil {
		t.Fatal(err)
	}
	main, err := os.ReadFile(filepath.Join(dir, "cmd", "server", "main.go"))
	if err != nil {
		t.Fatal(err)
	}
	modules, last := strings.Index(string(main), "messagebus.Module,"), strings.Index(string(main), "runtime.Lifecycle,")
	if modules < 0 || modules > last {
		t.Fatalf("main.go lists messagebus.Module at %d and runtime.Lifecycle at %d, want the module first:\n%s", modules, last, main)
	}
	for _, want := range []string{"0001_add_outbox.sql", "0002_add_messaging.sql"} {
		if _, err := os.Stat(filepath.Join(dir, "migrations", "mysql", "patches", want)); err != nil {
			t.Errorf("patch %s: %v", want, err)
		}
	}

	again := plan(add.CapabilityRequest{Capability: "messaging"})
	if len(again.Added)+len(again.Plan.Files)+len(again.Plan.Edits) != 0 {
		t.Fatalf("messaging on a service that has it plans %v, want nothing", again.Added)
	}
	if next := again.Next(); len(next) != 1 || !strings.Contains(next[0], "--context") {
		t.Fatalf("next = %v, want the command that prints the guide", next)
	}
}

func TestCapabilityRestoresTheServiceWhenTheBuildFails(t *testing.T) {
	dir := newService(t)
	before := snapshot(t, dir)
	failing := tools(&fakeGo{buildErr: errors.New("undefined: x")})
	c, err := add.PlanCapability(context.Background(), add.CapabilityRequest{Dir: dir, Capability: "messaging"}, failing)
	if err != nil {
		t.Fatal(err)
	}

	if err := add.WriteCapability(context.Background(), c, failing); err == nil {
		t.Fatal("a failed build returned no error")
	}

	if after := snapshot(t, dir); !maps.Equal(after, before) {
		t.Fatalf("the service changed after a failed build: %d files before, %d after", len(before), len(after))
	}
}

func TestCapabilityRefusesWhatItCannotAdd(t *testing.T) {
	for name, tc := range map[string]struct {
		req     add.CapabilityRequest
		prepare func(t *testing.T, dir string)
		want    string
	}{
		"unknown capability": {
			req:  add.CapabilityRequest{Capability: "cache"},
			want: "choose from outbox, idempotency, messaging, tasks",
		},
		"missing context": {
			req:  add.CapabilityRequest{Capability: "tasks", Context: "order"},
			want: "jimu add context order",
		},
		"another context": {
			req: add.CapabilityRequest{Capability: "tasks", Context: "order"},
			prepare: func(t *testing.T, dir string) {
				write(t, dir, "internal/business/billing/billing.go", "package billing\n")
			},
			want: "pass one of billing with --context",
		},
		"a config section already there": {
			req: add.CapabilityRequest{Capability: "tasks"},
			prepare: func(t *testing.T, dir string) {
				appendTo(t, dir, "configs/server/defaults.yml", "task:\n  concurrency: 1\n")
			},
			want: "already has the section task",
		},
		"a table already there": {
			req: add.CapabilityRequest{Capability: "outbox"},
			prepare: func(t *testing.T, dir string) {
				appendTo(t, dir, "migrations/mysql/schema.sql", "\n-- Owner: order\nCREATE TABLE `outbox_records` (id INT);\n")
			},
			want: "already creates the table outbox_records",
		},
		"a name the entry uses": {
			req: add.CapabilityRequest{Capability: "tasks"},
			prepare: func(t *testing.T, dir string) {
				write(t, dir, "cmd/server/task.go", "package main\n\nfunc task() {}\n")
			},
			want: "already uses the name task",
		},
		"an entry without Option": {
			req: add.CapabilityRequest{Capability: "tasks"},
			prepare: func(t *testing.T, dir string) {
				replaceIn(t, dir, "cmd/server/main.go", "type Option struct", "type Options struct")
			},
			want: "declares no type Option struct",
		},
	} {
		t.Run(name, func(t *testing.T) {
			tc.req.Dir = newService(t)
			if tc.prepare != nil {
				tc.prepare(t, tc.req.Dir)
			}
			_, err := add.PlanCapability(context.Background(), tc.req, tools(&fakeGo{}))
			if !errors.Is(err, usage.ErrUsage) || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("error = %v, want a usage error holding %q", err, tc.want)
			}
		})
	}
}

// Every rule and explain topic a guide names exists, so a guide never sends its reader to nothing.
func TestGuidesNameRulesAndTopicsThatExist(t *testing.T) {
	rule := regexp.MustCompile("`([a-z]+/[a-z0-9-]+)`")
	topic := regexp.MustCompile(`jimu\s+explain\s+([a-z][a-z0-9-]+)`)
	dir := newService(t)
	write(t, dir, "internal/business/order/order.go", "package order\n")
	for _, name := range skeleton.Names() {
		c, err := add.PlanCapability(context.Background(), add.CapabilityRequest{Dir: dir, Capability: name, Context: "order"}, tools(&fakeGo{}))
		if err != nil {
			t.Fatal(err)
		}
		named, topics := rule.FindAllStringSubmatch(c.Guide, -1), topic.FindAllStringSubmatch(c.Guide, -1)
		if len(named) == 0 {
			t.Errorf("the %s guide names no rule", name)
		}
		for _, m := range named {
			if _, ok := rules.Lookup(m[1]); !ok {
				t.Errorf("the %s guide names %s, which is no rule", name, m[1])
			}
		}
		for _, m := range topics {
			if _, _, ok := explain.Lookup(m[1]); !ok {
				t.Errorf("the %s guide names the topic %s, which explain does not hold", name, m[1])
			}
		}
	}
}

func appendTo(t *testing.T, dir, name, text string) {
	t.Helper()
	path := filepath.Join(dir, filepath.FromSlash(name))
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, append(data, text...), 0o600); err != nil {
		t.Fatal(err)
	}
}

func replaceIn(t *testing.T, dir, name, old, text string) {
	t.Helper()
	path := filepath.Join(dir, filepath.FromSlash(name))
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Contains(data, []byte(old)) {
		t.Fatalf("%s holds no %q", name, old)
	}
	if err := os.WriteFile(path, bytes.Replace(data, []byte(old), []byte(text), 1), 0o600); err != nil {
		t.Fatal(err)
	}
}
