package persistence

import (
	"context"

	"example.com/svc/internal/business/order/domain"
)

// SaveOrder persists an order through its repository.
func SaveOrder(ctx context.Context, orders domain.Repository, order *domain.Order) error {
	return orders.Save(ctx, order)
}
