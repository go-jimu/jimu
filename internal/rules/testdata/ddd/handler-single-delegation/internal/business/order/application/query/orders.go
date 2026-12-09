// Package query reads orders.
package query

import "context"

// Orders reads orders.
type Orders struct{}

// Get reads one order.
func (q *Orders) Get(ctx context.Context, id string) (string, error) { return id, nil }
