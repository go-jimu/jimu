package domain

import "context"

// OrderRepository stores orders.
type OrderRepository interface {
	Get(ctx context.Context, id string) (string, error)
}
