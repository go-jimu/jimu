package skeleton

import (
	"embed"
	"errors"
	"fmt"
	"path"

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

// Table is the CREATE TABLE statement add appends to schema.sql, a template outside every layer's files.
const Table = "context/table.sql.tmpl"

// Patch is the Intent, Compatibility and Reversal header of the patch that creates Table, a template outside every layer's files.
const Patch = "context/patch.sql.tmpl"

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
