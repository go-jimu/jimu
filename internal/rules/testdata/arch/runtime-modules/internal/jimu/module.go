// Package jimu composes the shared runtime.
package jimu

import (
	"go.uber.org/fx"

	"example.com/svc/internal/jimu/telemetry"
)

// Module composes the runtime modules every service has.
var Module = fx.Module("internal.jimu", telemetry.Module) // allowed
