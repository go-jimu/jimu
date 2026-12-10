package project

import (
	"slices"
	"strings"
)

// Database is the database a service keeps its data in, named as its migrations directory is.
type Database string

// Databases a go-jimu service runs on; the empty Database is none or unknown.
const (
	MySQL      Database = "mysql"
	PostgreSQL Database = "postgresql"
)

// Databases lists every database a service can be created on, the default first.
var Databases = []Database{MySQL, PostgreSQL}

var adapters = []struct {
	module   string
	database Database
}{
	{contrib + "/transaction/xorm", MySQL},
	{contrib + "/transaction/mysql", MySQL},
	{contrib + "/transaction/pgx", PostgreSQL},
}

// Title returns the database's name as prose writes it.
func (d Database) Title() string {
	switch d {
	case MySQL:
		return "MySQL"
	case PostgreSQL:
		return "PostgreSQL"
	}
	return string(d)
}

// AdapterDatabases returns the databases of the contrib transaction adapters go.mod requires directly, each once, in the order of Databases.
func (g GoMod) AdapterDatabases() []Database {
	var found []Database
	for _, d := range Databases {
		for _, a := range adapters {
			if a.database == d && slices.ContainsFunc(g.Requires, func(r Requirement) bool { return r.Path == a.module && !r.Indirect }) {
				found = append(found, d)
				break
			}
		}
	}
	return found
}

// DialectOf returns the database a migrations directory name stands for: mysql and postgresql, and names that start with mysql or postgres.
func DialectOf(directory string) Database {
	name := strings.ToLower(directory)
	switch {
	case strings.HasPrefix(name, "mysql"):
		return MySQL
	case strings.HasPrefix(name, "postgres"):
		return PostgreSQL
	}
	return ""
}

// DatabaseOf returns the database of a service: the one its contrib transaction adapter runs on, else the one its migrations directories name, and none when either source names two.
func DatabaseOf(g GoMod, migrations []string) Database {
	found := g.AdapterDatabases()
	if len(found) == 0 {
		for _, dir := range migrations {
			if d := DialectOf(dir); d != "" && !slices.Contains(found, d) {
				found = append(found, d)
			}
		}
	}
	if len(found) == 1 {
		return found[0]
	}
	return ""
}

// Dialect returns the database whose SQL the schema is written in: the one its directory names, else MySQL when a table declares InnoDB.
func (s Schema) Dialect() Database {
	if d := DialectOf(s.Database); d != "" {
		return d
	}
	if slices.ContainsFunc(s.Tables, func(t Table) bool { return t.Engine == "innodb" }) {
		return MySQL
	}
	return ""
}

// Database returns the service's database: the one its contrib transaction adapter runs on, by go.mod or by import, else the one its schemas are written for, and none when either source names two.
func (m *Model) Database() Database {
	found := m.AdapterDatabases()
	if len(found) == 0 {
		for _, s := range m.Artifacts.Schemas {
			if d := s.Dialect(); d != "" && !slices.Contains(found, d) {
				found = append(found, d)
			}
		}
	}
	if len(found) == 1 {
		return found[0]
	}
	return ""
}

// AdapterDatabases returns the databases of the contrib transaction adapters the service requires or imports, each once.
func (m *Model) AdapterDatabases() []Database {
	found := m.Artifacts.GoMod.AdapterDatabases()
	for _, a := range adapters {
		if m.imported[a.module] && !slices.Contains(found, a.database) {
			found = append(found, a.database)
		}
	}
	return found
}

// databaseCapabilities returns the capability of the service's database and of every database a schema is written for.
func (m *Model) databaseCapabilities() []Capability {
	named := []Database{m.Database()}
	for _, s := range m.Artifacts.Schemas {
		named = append(named, s.Dialect())
	}
	var caps []Capability
	if slices.Contains(named, MySQL) {
		caps = append(caps, CapMySQL)
	}
	if slices.Contains(named, PostgreSQL) {
		caps = append(caps, CapPostgreSQL)
	}
	return caps
}
