// Package taskhandler runs the order tasks.
package taskhandler

import (
	"context"

	"example.com/svc/internal/business/order/application"
)

// Handler runs the order tasks.
type Handler struct {
	app *application.Application
}

// CloseOrder runs the task of one order: the use case commits it alone.
func (h *Handler) CloseOrder(ctx context.Context, id string) error {
	return h.app.Close(ctx, id)
}
