package plan_test

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/go-jimu/jimu/internal/plan"
)

// snapshot maps every path under root to its content, with directories as "/".
func snapshot(t *testing.T, root string) map[string]string {
	t.Helper()
	tree := map[string]string{}
	err := filepath.WalkDir(root, func(name string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(root, name)
		if err != nil {
			return err
		}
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

func write(t *testing.T, root, name, data string) {
	t.Helper()
	path := filepath.Join(root, filepath.FromSlash(name))
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(data), 0o644); err != nil {
		t.Fatal(err)
	}
}

// Rollback after a failed later step leaves the tree as it was, whatever Apply and the later commands changed.
func TestRollbackRestoresTheTreeByteForByte(t *testing.T) {
	root := t.TempDir()
	write(t, root, "cmd/server/main.go", "package main\n")
	write(t, root, "migrations/mysql/schema.sql", "-- schema\n")
	write(t, root, "go.mod", "module example.com/shop\n")
	write(t, root, "proto/user/v1/user.proto", "syntax = \"proto3\";\n")
	before := snapshot(t, root)

	p := plan.Plan{
		Files: []plan.File{
			{Path: "internal/business/order/order.go", Data: []byte("package order\n")},
			{Path: "proto/order/v1/order.proto", Data: []byte("syntax = \"proto3\";\n")},
			{Path: "buf.yaml", Data: []byte("version: v2\n")},
		},
		Edits: []plan.File{
			{Path: "cmd/server/main.go", Data: []byte("package main\n\n// edited\n")},
			{Path: "migrations/mysql/schema.sql", Data: []byte("-- schema\n\nCREATE TABLE `order`;\n")},
		},
		Dirs:     []string{"gen/order"},
		Preserve: []string{"go.mod", "go.sum"},
	}
	applied, err := p.Apply(root)
	if err != nil {
		t.Fatal(err)
	}
	if got, _ := os.ReadFile(filepath.Join(root, "cmd/server/main.go")); !strings.Contains(string(got), "edited") {
		t.Fatalf("main.go = %q, want the edit applied", got)
	}
	write(t, root, "gen/order/v1/order.pb.go", "package orderv1\n")
	write(t, root, "go.mod", "module example.com/shop\n\nrequire example.com/x v1.0.0\n")
	write(t, root, "go.sum", "example.com/x v1.0.0 h1:abc\n")

	if err := applied.Rollback(); err != nil {
		t.Fatal(err)
	}
	after := snapshot(t, root)
	for name, data := range before {
		if after[name] != data {
			t.Errorf("%s = %q after rollback, want %q", name, after[name], data)
		}
	}
	for name := range after {
		if _, ok := before[name]; !ok {
			t.Errorf("%s remains after rollback", name)
		}
	}
}

// An edit or a directory the plan expects to create must match the tree, so a stale plan writes nothing.
func TestApplyRefusesAMissingEditTargetOrATakenDirectory(t *testing.T) {
	for name, p := range map[string]plan.Plan{
		"missing edit target": {Edits: []plan.File{{Path: "cmd/server/main.go", Data: []byte("x")}}},
		"taken directory":     {Dirs: []string{"gen"}},
	} {
		t.Run(name, func(t *testing.T) {
			root := t.TempDir()
			write(t, root, "gen/user.pb.go", "package gen\n")
			before := snapshot(t, root)
			if _, err := p.Apply(root); err == nil {
				t.Fatal("Apply() = nil error, want a refusal")
			}
			if after := snapshot(t, root); len(after) != len(before) {
				t.Fatalf("tree after a refused Apply = %v, want %v", after, before)
			}
		})
	}
}

func TestApplyNeverOverwrites(t *testing.T) {
	root := t.TempDir()
	write(t, root, "buf.yaml", "version: v2\n")
	_, err := plan.Plan{Files: []plan.File{{Path: "buf.yaml", Data: []byte("other")}}}.Apply(root)
	if !errors.Is(err, fs.ErrExist) {
		t.Fatalf("Apply() error = %v, want %v", err, fs.ErrExist)
	}
}
