package lint_test

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/go-jimu/jimu/internal/lint"
	"github.com/go-jimu/jimu/internal/rules"
)

func databaseService(t *testing.T, adapters ...string) string {
	t.Helper()
	stubs, err := filepath.Abs(filepath.Join("..", "testdata", "stubs", "contrib"))
	if err != nil {
		t.Fatal(err)
	}
	var imports strings.Builder
	for _, a := range adapters {
		imports.WriteString("\t_ \"github.com/go-jimu/contrib/transaction/" + a + "\"\n")
	}
	dir := t.TempDir()
	files := map[string]string{
		"go.mod":                             "module example.com/svc\n\ngo 1.26.0\n\nrequire github.com/go-jimu/contrib v0.0.0\n\nreplace github.com/go-jimu/contrib => " + stubs + "\n",
		"internal/jimu/database/database.go": "// Package database opens the service's database.\npackage database\n\nimport (\n" + imports.String() + ")\n",
	}
	for name, text := range files {
		path := filepath.Join(dir, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

func TestAServiceOnTwoDatabasesIsReported(t *testing.T) {
	t.Parallel()
	rule, _ := rules.Find(rules.All(), "schema/database-matches-adapter")
	res, err := lint.Run(t.Context(), lint.Config{Dir: databaseService(t, "xorm", "pgx"), Patterns: []string{"./..."}, Rules: []rules.Rule{rule}})
	if err != nil || len(res.LoadErrors) > 0 {
		t.Fatalf("Run: %v, load errors %q", err, res.LoadErrors)
	}
	if len(res.Diagnostics) != 1 || !strings.Contains(res.Diagnostics[0].Message, "the transaction adapters of MySQL and PostgreSQL") {
		t.Errorf("diagnostics %+v, want one naming both databases", res.Diagnostics)
	}
}

func TestAFullRunSaysWhichRulesAMissingSchemaLeftOut(t *testing.T) {
	t.Parallel()
	for adapter, schema := range map[string]string{"pgx": "migrations/postgresql/schema.sql", "mysql": "migrations/mysql/schema.sql"} {
		res, err := lint.Run(t.Context(), lint.Config{Dir: databaseService(t, adapter), Patterns: []string{"./..."}})
		if err != nil || len(res.LoadErrors) > 0 {
			t.Fatalf("%s: Run: %v, load errors %q", adapter, err, res.LoadErrors)
		}
		named := func(w string) bool {
			return strings.Contains(w, "has a database and no "+schema) && strings.Contains(w, "schema/sql-cross-owner") && strings.Contains(w, "schema/prohibited-types-and-ddl")
		}
		if slices.ContainsFunc(res.Warnings, func(w string) bool { return strings.Contains(w, "schema/table-owner-exclusive") }) {
			t.Errorf("%s: warnings %q name schema/table-owner-exclusive, which reads xorm and would stay out with a schema too", adapter, res.Warnings)
		}
		if !slices.ContainsFunc(res.Warnings, named) {
			t.Errorf("%s: warnings %q lack the notice that names %s and the rules left out", adapter, res.Warnings, schema)
		}
	}
}
