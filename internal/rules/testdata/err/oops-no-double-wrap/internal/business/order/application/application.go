// Package application holds the order use cases.
package application

import (
	"context"
	"strconv"

	"github.com/samber/oops"

	"example.com/svc/internal/business/order/domain"
)

// Application runs the order use cases.
type Application struct {
	orders domain.Repository
}

// Get reads an order by its numeric ID.
func (a *Application) Get(ctx context.Context, raw string) (*domain.Order, error) {
	if _, err := parseID(raw); err != nil {
		return nil, oops.With("id", raw).Wrap(err) // allowed
	}
	order, err := a.orders.Get(ctx, raw)
	if err != nil {
		return nil, oops.Wrap(err) // want `oops.Wrap wraps the error domain.Repository.Get already returns`
	}
	return order, nil
}

// Pay pays an order.
func (a *Application) Pay(ctx context.Context, id string) error {
	order, err := a.Get(ctx, id)
	if err != nil {
		return oops.With("order_id", id).Wrapf(err, "pay") // want `oops.OopsErrorBuilder.Wrapf wraps the error application.Application.Get already returns`
	}
	return order.Pay()
}

func parseID(raw string) (int, error) {
	return strconv.Atoi(raw)
}
