// Package pgx is a stub for jimu lint fixtures.
package pgx

import "context"

// Conn is a stub connection.
type Conn struct{}

// Connect opens a stub connection.
func Connect(ctx context.Context, dsn string) (*Conn, error) { return &Conn{}, nil }
