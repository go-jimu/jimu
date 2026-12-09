// Package idempotency is a stub for jimu lint fixtures.
package idempotency

import "context"

// Stub keeps the package non-empty.
const Stub = 1

// Guard is a stub idempotency guard.
type Guard struct{}

// Request identifies a protected operation.
type Request struct {
	Scope       string
	Key         string
	Fingerprint string
}

// Do runs fn once per request.
func Do[Res any](ctx context.Context, g *Guard, req Request, fn func(context.Context) (Res, error)) (Res, bool, error) {
	res, err := fn(ctx)
	return res, false, err
}

// DoWithin runs fn once per request inside a transaction.
func DoWithin[Res any](ctx context.Context, g *Guard, req Request, fn func(context.Context) (Res, error)) (Res, bool, error) {
	res, err := fn(ctx)
	return res, false, err
}

// Fingerprint digests req.
func Fingerprint(req any) (string, error) { return "", nil }
