// Package connectrpc serves the order RPCs.
package connectrpc

import (
	"context"

	"example.com/svc/internal/business/order/application"
	"example.com/svc/internal/business/order/application/query"
)

// Handler serves OrderService.
type Handler struct {
	app    *application.Application
	orders *query.Orders
}

// Pay delegates once.
func (h *Handler) Pay(ctx context.Context, id string) (string, error) {
	if err := h.app.Pay(ctx, id); err != nil { // allowed
		return "", err
	}
	return application.Receipt{ID: id}.Label(), nil
}

// PayAndShip orchestrates two use cases.
func (h *Handler) PayAndShip(ctx context.Context, id string) (string, error) {
	if err := h.app.Pay(ctx, id); err != nil {
		return "", err
	}
	if err := ship(ctx, h.app, id); err != nil {
		return "", err
	}
	return h.orders.Get(ctx, id) // want `PayAndShip calls a second use case, application.Application.Get|PayAndShip calls a second use case, query.Orders.Get`
}

func ship(ctx context.Context, app *application.Application, id string) error {
	return app.Ship(ctx, id) // want `PayAndShip calls a second use case, application.Application.Ship`
}
