// Package transaction is a stub for jimu lint fixtures.
package transaction

import "context"

// Stub keeps the package non-empty.
const Stub = 1

// Transactor runs fn in a transaction.
type Transactor interface {
	Within(ctx context.Context, fn func(context.Context) error) error
}

// Manager is the stub Transactor implementation.
type Manager struct{}

// Within runs fn in a transaction.
func (m *Manager) Within(ctx context.Context, fn func(context.Context) error) error { return fn(ctx) }

// Detach returns a ctx outside the transaction.
func Detach(ctx context.Context) context.Context { return ctx }
