package domain

import "context"

// Repository stores orders.
type Repository interface {
	Get(ctx context.Context, id string) (string, error)
}
