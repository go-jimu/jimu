package project_test

import (
	"slices"
	"testing"

	"github.com/go-jimu/jimu/internal/project"
)

const contribModule = "github.com/go-jimu/contrib"

func requires(paths ...string) project.GoMod {
	var g project.GoMod
	for _, p := range paths {
		g.Requires = append(g.Requires, project.Requirement{Path: p})
	}
	return g
}

func TestDatabaseOfReadsTheAdapterBeforeTheMigrations(t *testing.T) {
	cases := []struct {
		name       string
		gomod      project.GoMod
		migrations []string
		want       project.Database
	}{
		{"the xorm adapter runs on MySQL", requires(contribModule + "/transaction/xorm"), nil, project.MySQL},
		{"the database/sql adapter runs on MySQL", requires(contribModule + "/transaction/mysql"), nil, project.MySQL},
		{"the pgx adapter runs on PostgreSQL", requires(contribModule + "/transaction/pgx"), nil, project.PostgreSQL},
		{"the adapter wins over the directory", requires(contribModule + "/transaction/pgx"), []string{"mysql"}, project.PostgreSQL},
		{"both MySQL adapters are one database", requires(contribModule+"/transaction/xorm", contribModule+"/transaction/mysql"), nil, project.MySQL},
		{"adapters of two databases name none", requires(contribModule+"/transaction/xorm", contribModule+"/transaction/pgx"), []string{"mysql"}, ""},
		{"without an adapter the directory names it", requires("xorm.io/xorm"), []string{"postgresql"}, project.PostgreSQL},
		{"a store beside the database is left out", project.GoMod{}, []string{"clickhouse", "mysql"}, project.MySQL},
		{"directories of two databases name none", project.GoMod{}, []string{"mysql", "postgresql"}, ""},
		{"nothing names none", project.GoMod{}, nil, ""},
	}
	for _, c := range cases {
		if got := project.DatabaseOf(c.gomod, c.migrations); got != c.want {
			t.Errorf("%s: DatabaseOf = %q, want %q", c.name, got, c.want)
		}
	}
}

func TestAdapterDatabasesLeavesIndirectRequirementsOut(t *testing.T) {
	g := project.GoMod{Requires: []project.Requirement{
		{Path: contribModule + "/transaction/pgx", Indirect: true},
		{Path: contribModule + "/transaction/xorm"},
	}}
	if got := g.AdapterDatabases(); !slices.Equal(got, []project.Database{project.MySQL}) {
		t.Errorf("AdapterDatabases = %q, want MySQL alone", got)
	}
}

func TestSchemaDialectIsTheDirectoryThenTheEngine(t *testing.T) {
	innodb := project.ParseSchema("migrations/main/schema.sql", []byte("CREATE TABLE t (id int) ENGINE=InnoDB;"))
	innodb.Database = "main"
	plain := project.ParseSchema("migrations/main/schema.sql", []byte("CREATE TABLE t (id int);"))
	plain.Database = "main"
	named := plain
	named.Database = "postgresql"
	if innodb.Dialect() != project.MySQL || plain.Dialect() != "" || named.Dialect() != project.PostgreSQL {
		t.Errorf("Dialect: InnoDB table %q, plain table %q, postgresql directory %q", innodb.Dialect(), plain.Dialect(), named.Dialect())
	}
}

const postgresqlSchema = `-- Owner: order
CREATE TABLE "order" (
  id TEXT COLLATE "C" NOT NULL PRIMARY KEY CHECK (char_length(id) <= 36),
  total DOUBLE PRECISION NOT NULL,
  label CHARACTER VARYING(64) NOT NULL,
  code CHARACTER(3) NOT NULL,
  seen_at TIMESTAMP(3) WITHOUT TIME ZONE NOT NULL,
  paid_at TIMESTAMP WITH TIME ZONE NOT NULL,
  open_at TIME WITH TIME ZONE NOT NULL,
  made_at TIMESTAMPTZ NOT NULL,
  amount NUMERIC(12,2) NOT NULL,
  number BIGINT GENERATED ALWAYS AS IDENTITY,
  payload JSONB
);
CREATE INDEX order_paid_idx ON "order" (paid_at) WHERE amount > 0;
COMMENT ON TABLE "order" IS 'Orders';
CREATE TYPE order_state AS ENUM ('open', 'paid');
`

func TestParseSchemaReadsPostgreSQL(t *testing.T) {
	s := project.ParseSchema("migrations/postgresql/schema.sql", []byte(postgresqlSchema))
	if s.Err != nil || len(s.Tables) != 1 {
		t.Fatalf("ParseSchema: err %v, %d tables", s.Err, len(s.Tables))
	}
	table := s.Tables[0]
	if table.Name != "order" || table.Owner != "order" {
		t.Errorf("table %q owned by %q, want order owned by order", table.Name, table.Owner)
	}
	want := []string{"text", "double", "varchar", "char", "timestamp", "timestamptz", "timetz", "timestamptz", "numeric", "bigint", "jsonb"}
	var got []string
	for _, c := range table.Columns {
		got = append(got, c.Type)
	}
	if !slices.Equal(got, want) {
		t.Errorf("column types %q, want %q", got, want)
	}
	if len(table.Indexes) != 1 || table.Indexes[0].Kind != project.IndexPrimary || !slices.Equal(table.Indexes[0].Columns, []string{"id"}) {
		t.Errorf("indexes %+v, want the primary key the id column declares", table.Indexes)
	}
	var kinds []string
	for _, st := range s.Statements {
		kinds = append(kinds, st.Kind)
	}
	if !slices.Equal(kinds, []string{"TABLE", "INDEX", "TYPE"}) {
		t.Errorf("statements %q, want TABLE, INDEX and TYPE", kinds)
	}
}

func TestParseSchemaQuotesAsItsDatabaseDoes(t *testing.T) {
	src := []byte("CREATE FUNCTION f() RETURNS int AS $body$ SELECT 1; -- it's text $body$ LANGUAGE sql;\n" +
		"CREATE TABLE \"t\" (a TEXT DEFAULT 'a\\', b INT); --no space\n" +
		"CREATE INDEX i ON \"t\" ((a #>> '{}'));\n")
	s := project.ParseSchema("migrations/postgresql/schema.sql", src)
	if s.Err != nil || len(s.Statements) != 3 || len(s.Tables) != 1 || s.Tables[0].Name != "t" || len(s.Tables[0].Columns) != 2 {
		t.Errorf("PostgreSQL: err %v, statements %+v, tables %+v", s.Err, s.Statements, s.Tables)
	}
	mysql := project.ParseSchema("migrations/mysql/schema.sql", []byte("CREATE TABLE `t` (a int COMMENT \"it's \\\"quoted\\\"\"); # note\n"))
	if mysql.Err != nil || len(mysql.Tables) != 1 || !mysql.Tables[0].Columns[0].Comment {
		t.Errorf("MySQL: err %v, tables %+v", mysql.Err, mysql.Tables)
	}
}
