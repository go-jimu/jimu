package skeleton

import "embed"

// Base is the layer every service starts from.
const Base = "base"

// Layers add renders a bounded context from; see the package doc.
const (
	Context         = "context"
	ContextLocal    = "context-local"
	ContextExternal = "context-external"
	Buf             = "buf"
)

// Table is the CREATE TABLE statement add appends to schema.sql, a template outside every layer's files.
const Table = "context/table.sql.tmpl"

// FS holds every layer, one top-level directory each.
//
//go:embed all:base all:outbox all:idempotency all:messaging all:tasks all:context all:context-local all:context-external all:buf
var FS embed.FS
