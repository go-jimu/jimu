package application

import (
	"context"

	"github.com/go-jimu/components/idempotency"

	"example.com/svc/internal/business/order/domain"
)

// Application runs order use cases.
type Application struct {
	guard  *idempotency.Guard
	orders domain.Repository
}

// CreateSafe uses DoWithin for a local aggregate write.
func (a *Application) CreateSafe(ctx context.Context, order *domain.Order) error {
	_, _, err := idempotency.DoWithin(ctx, a.guard, idempotency.Request{Scope: "order.create", Key: order.ID}, func(ctx context.Context) (string, error) {
		return order.ID, a.orders.Save(ctx, order) // allowed
	})
	return err
}

// CreateUnsafe writes an aggregate inside idempotency.Do.
func (a *Application) CreateUnsafe(ctx context.Context, order *domain.Order) error {
	_, _, err := idempotency.Do(ctx, a.guard, idempotency.Request{Scope: "order.create", Key: order.ID}, func(ctx context.Context) (string, error) {
		return order.ID, a.orders.Save(ctx, order) // want `domain.Repository.Save runs inside an idempotency.Do callback`
	})
	return err
}
