package skeleton

import "embed"

// Base is the layer every service starts from.
const Base = "base"

// FS holds every layer, one top-level directory each.
//
//go:embed all:base all:outbox all:idempotency all:messaging all:tasks
var FS embed.FS
