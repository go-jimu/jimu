// Package sweep is a stub for jimu lint fixtures.
package sweep

import "context"

type config struct{}

// Option mirrors the components type.
type Option func(*config)

// WithConcurrency mirrors the components function.
func WithConcurrency(n int) Option { return nil }

// Each mirrors the components function.
func Each[T any](ctx context.Context, due func(context.Context) ([]T, error), work func(context.Context, T) error, opts ...Option) error {
	return nil
}
