// Package idempotency is a stub for jimu lint fixtures.
package idempotency

import (
	"context"

	"github.com/go-jimu/components/transaction"
)

// Stub keeps the package non-empty.
const Stub = 1

// ErrOutcomeUnknown mirrors the components sentinel.
var ErrOutcomeUnknown = transaction.ErrOutcomeUnknown

// Guard mirrors the components type.
type Guard struct{}

// Request mirrors the components type.
type Request struct {
	Scope       string
	Key         string
	Fingerprint string
}

// Do mirrors the components function.
func Do[Res any](ctx context.Context, g *Guard, req Request, fn func(context.Context) (Res, error)) (Res, bool, error) {
	res, err := fn(ctx)
	return res, false, err
}

// DoWithin mirrors the components function.
func DoWithin[Res any](ctx context.Context, g *Guard, req Request, fn func(context.Context) (Res, error)) (Res, bool, error) {
	res, err := fn(ctx)
	return res, false, err
}

// Execute mirrors the components method.
func (g *Guard) Execute(ctx context.Context, req Request, fn func(context.Context) ([]byte, error)) ([]byte, bool, error) {
	res, err := fn(ctx)
	return res, false, err
}

// ExecuteWithin mirrors the components method.
func (g *Guard) ExecuteWithin(ctx context.Context, req Request, fn func(context.Context) ([]byte, error)) ([]byte, bool, error) {
	res, err := fn(ctx)
	return res, false, err
}

// Fingerprint mirrors the components function.
func Fingerprint(req any) (string, error) { return "", nil }
