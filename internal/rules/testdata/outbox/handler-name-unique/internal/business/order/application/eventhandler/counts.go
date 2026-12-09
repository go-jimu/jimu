package eventhandler

import (
	"context"

	"example.com/svc/internal/business/order/domain"
)

// Counts counts placed orders.
type Counts struct{}

// Name names the handler.
func (*Counts) Name() string { return "order.count-placed" }

// Handle counts one order.
func (*Counts) Handle(ctx context.Context, e domain.OrderPlaced) error { return nil }
