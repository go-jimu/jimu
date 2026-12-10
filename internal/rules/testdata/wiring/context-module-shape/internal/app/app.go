// Package app holds the options the entry and the service's tests run.
package app

import (
	"go.uber.org/fx"

	"example.com/svc/internal/business/refund"
)

// Options composes the contexts.
func Options() fx.Option {
	return fx.Options(refund.Module)
}
