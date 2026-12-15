// Package connectrpc serves the order RPCs.
package connectrpc

import (
	"context"
	"errors"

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
	if err := ship(ctx, h.app, id); err != nil { // want `PayAndShip calls a second use case on one path through connectrpc.ship`
		return "", err
	}
	return h.orders.Get(ctx, id) // want `PayAndShip calls a second use case on one path, application.Application.Get|PayAndShip calls a second use case on one path, query.Orders.Get`
}

func ship(ctx context.Context, app *application.Application, id string) error {
	return app.Ship(ctx, id) // allowed: each handler that calls ship second is reported at its call
}

// QuoteAndShip orchestrates through the helper another handler calls second, and is reported for itself.
func (h *Handler) QuoteAndShip(ctx context.Context, id string) error {
	if _, err := h.app.Quote(ctx, id); err != nil {
		return err
	}
	return ship(ctx, h.app, id) // want `QuoteAndShip calls a second use case on one path through connectrpc.ship`
}

// ShipAll ships every order of a batch through the helper.
func (h *Handler) ShipAll(ctx context.Context, ids []string) error {
	for _, id := range ids {
		if err := ship(ctx, h.app, id); err != nil { // want `ShipAll calls a use case in a loop through connectrpc.ship`
			return err
		}
	}
	return nil
}

// Settle delegates once to a helper that orchestrates, which is reported where the second call is.
func (h *Handler) Settle(ctx context.Context, id string) error {
	return payThenShip(ctx, h.app, id) // allowed: the second use case is payThenShip's
}

func payThenShip(ctx context.Context, app *application.Application, id string) error {
	if err := app.Pay(ctx, id); err != nil {
		return err
	}
	return app.Ship(ctx, id) // want `payThenShip calls a second use case on one path, application.Application.Ship`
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

// Checkout pays through a method of the handler, then ships.
func (h *Handler) Checkout(ctx context.Context, id string) error {
	if err := h.pay(ctx, id); err != nil {
		return err
	}
	return h.app.Ship(ctx, id) // want `Checkout calls a second use case on one path, application.Application.Ship`
}

func (h *Handler) pay(ctx context.Context, id string) error {
	return h.app.Pay(ctx, id)
}

// PayCommand validates the command, delegates once and maps a missing order to its code.
func (h *Handler) PayCommand(ctx context.Context, id string) (int, error) {
	cmd := &application.PayOrder{ID: id}
	if err := cmd.Validate(); err != nil {
		return 3, err
	}
	err := h.app.PayOrder(ctx, cmd) // allowed: validating the command runs no use case
	var notFound *application.NotFoundError
	if errors.As(err, &notFound) {
		return notFound.Code(), err // allowed: reading the error runs no use case
	}
	return 0, err
}

// Quote prices an order, or returns an empty quote for a cached request.
func (h *Handler) Quote(ctx context.Context, id string, cached bool) (string, error) {
	res, err := h.app.Quote(ctx, id)
	if err != nil {
		return "", err
	}
	if cached {
		res = &application.QuoteResult{}
	}
	return res.Token(), nil // allowed: reading the result runs no use case
}
