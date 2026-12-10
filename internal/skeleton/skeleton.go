package skeleton

import (
	"embed"
	"errors"
	"fmt"
	"path"
	"slices"
	"strings"

	"github.com/go-jimu/jimu/internal/project"
)

// Base is the layer every service starts from.
const Base = "base"

// Layers add renders a bounded context from; see the package doc.
const (
	Context         = "context"
	ContextLocal    = "context-local"
	ContextExternal = "context-external"
	Buf             = "buf"
)

// CodeOwners is the layer new adds with --owner: .github/CODEOWNERS naming .Owner for the files that set the service's gates.
const CodeOwners = "codeowners"

// ErrUnknownDatabase marks a database the skeleton has no part for.
var ErrUnknownDatabase = errors.New("unknown database")

// Table returns the CREATE TABLE statement add appends to schema.sql on database, a template outside every layer's files.
func Table(database project.Database) string {
	return path.Join(Context, string(database), "table.sql.tmpl")
}

// Patch returns the Intent, Compatibility and Reversal header of the patch that creates Table on database, a template outside every layer's files.
func Patch(database project.Database) string {
	return path.Join(Context, string(database), "patch.sql.tmpl")
}

// Database returns the database name names, MySQL when name is empty.
func Database(name string) (project.Database, error) {
	if name == "" {
		return project.Databases[0], nil
	}
	if d := project.Database(name); slices.Contains(project.Databases, d) {
		return d, nil
	}
	names := make([]string, len(project.Databases))
	for i, d := range project.Databases {
		names[i] = string(d)
	}
	return "", fmt.Errorf("%w %q; choose from %s", ErrUnknownDatabase, name, strings.Join(names, ", "))
}

// FS holds every layer, one top-level directory each.
//
//go:embed all:base all:outbox all:idempotency all:messaging all:tasks all:context all:context-local all:context-external all:buf all:codeowners
var FS embed.FS

// BufVersion returns pinned, or the BUF_VERSION the skeleton's Makefile pins when the service pins none.
func BufVersion(pinned string) (string, error) {
	if pinned != "" {
		return pinned, nil
	}
	data, err := FS.ReadFile(path.Join(Base, "files", "Makefile.tmpl"))
	if err != nil {
		return "", fmt.Errorf("read the skeleton Makefile: %w", err)
	}
	if version := project.BufVersionIn(data); version != "" {
		return version, nil
	}
	return "", errors.New("the skeleton Makefile pins no BUF_VERSION; add BUF_VERSION ?= <version> to internal/skeleton/base/files/Makefile.tmpl")
}
