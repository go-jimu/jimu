package domain

import "context"

// Order is an aggregate.
type Order struct{ ID string }

// Repository stores orders.
type Repository interface {
	Save(ctx context.Context, order *Order) error
	Remove(ctx context.Context, id string) error
}
