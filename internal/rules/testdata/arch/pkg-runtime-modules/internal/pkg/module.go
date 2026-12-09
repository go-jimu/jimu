// Package pkg composes the shared runtime.
package pkg

import (
	"go.uber.org/fx"

	"example.com/svc/internal/pkg/telemetry"
)

// Module composes the runtime modules every service has.
var Module = fx.Module("internal.pkg", telemetry.Module) // allowed
