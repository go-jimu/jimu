// Package xorm is a stub for jimu lint fixtures.
package xorm

import "context"

// Stub keeps the package non-empty.
const Stub = 1

// DB is a stub transaction-aware database.
type DB struct{}

// Session returns the session bound to ctx.
func (db *DB) Session(ctx context.Context) *Session { return &Session{} }

// Session is a stub session.
type Session struct{}
