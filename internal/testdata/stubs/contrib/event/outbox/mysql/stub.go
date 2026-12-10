// Package mysql is a stub for jimu lint fixtures.
package mysql

import "context"

// Store is a stub store.
type Store struct{}

// CreateTable creates the store's table.
func (s *Store) CreateTable(ctx context.Context) error { return nil }
