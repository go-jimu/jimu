// Package xorm is a stub for jimu lint fixtures.
package xorm

import "context"

// Stub keeps the package non-empty.
const Stub = 1

// Store is a stub store.
type Store struct{}

// CreateTable creates the store's table.
func (s *Store) CreateTable(ctx context.Context) error { return nil }
