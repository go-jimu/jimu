// Package retry is a stub for jimu lint fixtures.
package retry

import (
	"context"
	"time"
)

// Stub keeps the package non-empty.
const Stub = 1

type config struct{}

// Option mirrors the components type.
type Option func(*config)

// Do mirrors the components function.
func Do(ctx context.Context, fn func(context.Context) error, opts ...Option) error { return fn(ctx) }

// DoValue mirrors the components function.
func DoValue[T any](ctx context.Context, fn func(context.Context) (T, error), opts ...Option) (T, error) {
	return fn(ctx)
}

// WithIf mirrors the components function.
func WithIf(pred func(error) bool) Option { return nil }

// WithErrors mirrors the components function.
func WithErrors(targets ...error) Option { return nil }

// WithMaxAttempts mirrors the components function.
func WithMaxAttempts(n int) Option { return nil }

// WithMaxElapsed mirrors the components function.
func WithMaxElapsed(d time.Duration) Option { return nil }
