// Package reaction reacts to order events.
package reaction

import (
	"context"

	"github.com/go-jimu/components/event"

	"example.com/svc/internal/business/order/application"
)

// Invoicing is an event handler, recognised by the event.Handler it implements.
type Invoicing struct {
	app *application.Application
}

// Listening names the events Invoicing handles.
func (h *Invoicing) Listening() []event.Kind { return nil }

// Handle pays and ships in one handler.
func (h *Invoicing) Handle(ctx context.Context, e event.Event) {
	_ = h.app.Pay(ctx, "id")  // allowed
	_ = h.app.Ship(ctx, "id") // want `Handle calls a second use case on one path, application.Application.Ship`
}

// Helper is a plain type in the same package, outside the rule.
type Helper struct {
	app *application.Application
}

// Both calls two use cases outside a handler.
func (h *Helper) Both(ctx context.Context) {
	_ = h.app.Pay(ctx, "id")  // allowed
	_ = h.app.Ship(ctx, "id") // allowed: Helper is no handler
}

// Shipping is an event handler that prepares its own state before it delegates.
type Shipping struct {
	app      *application.Application
	prepared bool
}

// Listening names the events Shipping handles.
func (h *Shipping) Listening() []event.Kind { return nil }

// Handle prepares, then ships once.
func (h *Shipping) Handle(ctx context.Context, e event.Event) {
	h.Prepare(ctx)
	_ = h.app.Ship(ctx, "id") // allowed: Prepare is the handler's own method
}

// Prepare marks the handler ready.
func (h *Shipping) Prepare(ctx context.Context) { h.prepared = ctx.Err() == nil }
