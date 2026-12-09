// Package logging is a stub for jimu lint fixtures.
package logging

import (
	"context"
	"log/slog"
)

// Stub keeps the package non-empty.
const Stub = 1

// Error returns the attr that logs err.
func Error(err error) slog.Attr { return slog.Any("error", err) }

// FromContext returns the logger in ctx.
func FromContext(ctx context.Context) *slog.Logger { return slog.Default() }
