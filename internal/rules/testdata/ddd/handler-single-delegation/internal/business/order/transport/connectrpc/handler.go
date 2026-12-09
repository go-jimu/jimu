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
	return h.orders.Get(ctx, id) // want `PayAndShip calls a second use case on one path, application.Application.Get|PayAndShip calls a second use case on one path, query.Orders.Get`
}

func ship(ctx context.Context, app *application.Application, id string) error {
	return app.Ship(ctx, id) // want `PayAndShip calls a second use case on one path, application.Application.Ship`
}

// Transition routes each action to the one use case it stands for.
func (h *Handler) Transition(ctx context.Context, id, action string) error {
	switch action {
	case "pay":
		return h.app.Pay(ctx, id) // allowed: one use case per path
	case "ship":
		return h.app.Ship(ctx, id) // allowed: one use case per path
	}
	if action == "settle" {
		if err := h.app.Pay(ctx, id); err != nil { // allowed
			return err
		}
	} else {
		return h.app.Ship(ctx, id) // allowed: the else branch excludes Pay
	}
	return nil
}

// PayAll pays every order of a batch, one use case call per item.
func (h *Handler) PayAll(ctx context.Context, ids []string) error {
	for _, id := range ids {
		if err := h.app.Pay(ctx, id); err != nil { // want `PayAll calls the use case application.Application.Pay in a loop`
			return err
		}
	}
	return nil
}
