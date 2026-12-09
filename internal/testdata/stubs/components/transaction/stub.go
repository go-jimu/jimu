// Package transaction is a stub for jimu lint fixtures.
package transaction

import (
	"context"
	"errors"
)

// Stub keeps the package non-empty.
const Stub = 1

// ErrOutcomeUnknown mirrors the components sentinel.
var ErrOutcomeUnknown = errors.New("transaction: commit outcome is unknown")

// Transactor mirrors the components interface.
type Transactor interface {
	Within(ctx context.Context, fn func(context.Context) error) error
}

// Manager mirrors the components type.
type Manager struct{}

// Within runs fn.
func (m *Manager) Within(ctx context.Context, fn func(context.Context) error) error { return fn(ctx) }

// WithinOrJoin runs fn.
func (m *Manager) WithinOrJoin(ctx context.Context, fn func(context.Context) error) error {
	return fn(ctx)
}

// Detach returns ctx.
func Detach(ctx context.Context) context.Context { return ctx }
