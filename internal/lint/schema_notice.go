package lint

import (
	"fmt"
	"slices"
	"strings"

	"github.com/go-jimu/jimu/internal/project"
	"github.com/go-jimu/jimu/internal/rules"
)

// schemaNotice returns the warning of a full run on a service that has a database, by its transaction adapter or by xorm, and no migrations/<db>/schema.sql, naming the selected rules that a schema would activate, whose directory also names the database when no adapter does.
func schemaNotice(selected []rules.Rule, m *project.Model) []string {
	if m.Has(project.CapSchema) || !m.Has(project.CapXorm) && len(m.AdapterDatabases()) == 0 {
		return nil
	}
	var inactive []string
	unnamed := m.Database() == ""
	withSchema := func(c project.Capability) bool {
		return c == project.CapSchema || m.Has(c) || unnamed && (c == project.CapMySQL || c == project.CapPostgreSQL)
	}
	for _, r := range selected {
		runsWithSchema := (len(r.When) == 0 || slices.ContainsFunc(r.When, withSchema)) && !slices.ContainsFunc(r.Also, func(c project.Capability) bool { return !withSchema(c) })
		if !r.Active(m) && runsWithSchema {
			inactive = append(inactive, r.ID)
		}
	}
	if len(inactive) == 0 {
		return nil
	}
	slices.Sort(inactive)
	database := "<db>"
	if d := m.Database(); d != "" {
		database = string(d)
	}
	return []string{fmt.Sprintf(
		"the service has a database and no migrations/%[1]s/schema.sql, so %[2]d rules that read the schema did not run: %[3]s. jimu reads the complete current schema of the database from migrations/%[1]s/schema.sql and its patches from migrations/%[1]s/patches/*.sql; keep the schema there to have it checked. See go tool jimu explain schema-layout",
		database, len(inactive), strings.Join(inactive, ", "))}
}
