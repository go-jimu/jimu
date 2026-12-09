// Package scheduler provides the scheduler.
package scheduler

import "go.uber.org/fx"

// Module provides the scheduler.
var Module = fx.Module("internal.scheduler") // allowed: internal/app composes it, and cmd/server runs internal/app
