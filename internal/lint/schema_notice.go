package lint

import (
	"fmt"
	"slices"
	"strings"

	"github.com/go-jimu/jimu/internal/project"
	"github.com/go-jimu/jimu/internal/rules"
)

// schemaNotice returns the warning of a full run on a service that uses xorm and has no migrations/<db>/schema.sql, naming the selected rules that stay inactive without one.
func schemaNotice(selected []rules.Rule, m *project.Model) []string {
	if !m.Has(project.CapXorm) || m.Has(project.CapSchema) {
		return nil
	}
	var inactive []string
	for _, r := range selected {
		needsSchema := slices.Contains(r.When, project.CapSchema) || slices.Contains(r.When, project.CapMySQL)
		if needsSchema && !r.Active(m) {
			inactive = append(inactive, r.ID)
		}
	}
	if len(inactive) == 0 {
		return nil
	}
	slices.Sort(inactive)
	return []string{fmt.Sprintf(
		"the service uses xorm and has no migrations/<db>/schema.sql, so %d rules that read the schema did not run: %s. jimu reads the complete current schema of each database from migrations/<db>/schema.sql and its patches from migrations/<db>/patches/*.sql; keep the schema there to have it checked. See go tool jimu explain schema-layout",
		len(inactive), strings.Join(inactive, ", "))}
}
