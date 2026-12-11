// Package runtime composes the shared runtime.
package runtime

import (
	"go.uber.org/fx"

	"example.com/svc/internal/pkg/runtime/telemetry"
)

// Module composes the runtime modules every service has.
var Module = fx.Module("internal.runtime", telemetry.Module) // allowed
