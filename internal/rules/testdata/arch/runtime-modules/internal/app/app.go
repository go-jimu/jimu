// Package app holds the options the entry and the service's tests run.
package app

import (
	"go.uber.org/fx"

	"example.com/svc/internal/pkg/runtime/scheduler"
)

// Options composes the runtime modules.
func Options() fx.Option {
	return fx.Options(scheduler.Module)
}
