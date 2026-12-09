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
