// Package lifecycle is a stub for jimu lint fixtures.
package lifecycle

import "context"

// Stub keeps the package non-empty.
const Stub = 1

// Service mirrors the components interface.
type Service interface {
	Start(ctx context.Context) error
	Shutdown(ctx context.Context) error
}

// Runner mirrors the components interface.
type Runner interface {
	Run(ctx context.Context) error
	Shutdown(ctx context.Context) error
}
