// Package application holds the Ports the order use cases call.
package application

import (
	"context"

	"example.com/svc/internal/business/order/domain"
)

// WarehouseNotifier tells the warehouse of an order.
type WarehouseNotifier interface {
	NotifyPlaced(ctx context.Context, placed domain.OrderPlaced) error
}
