// Package audit records who did what.
package audit

import (
	_ "log/slog" // allowed: a shared component only outer layers import uses what they may
	_ "net/http" // allowed

	_ "example.com/svc/gen/order/private/v1"          // want "A shared component depends on a context, the runtime, a client or a contract"
	_ "example.com/svc/internal/business/order"       // want "A shared component depends on a context, the runtime, a client or a contract"
	_ "example.com/svc/internal/pkg/clients/github"   // want "Move the package into internal/pkg/runtime when the process starts or composes it"
	_ "example.com/svc/internal/pkg/clock"            // allowed: its sibling packages
	_ "example.com/svc/internal/pkg/runtime/database" // want "A shared component depends on a context, the runtime, a client or a contract"
	_ "github.com/go-jimu/components/transaction"     // allowed
	_ "go.uber.org/fx"                                // want `internal/pkg/audit imports go.uber.org/fx\. A library wires itself.*move the fx declaration into a module of internal/pkg/runtime`
)
