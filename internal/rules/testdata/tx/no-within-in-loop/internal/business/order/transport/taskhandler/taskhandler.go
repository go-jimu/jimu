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

// CloseAll calls the use case once for each order, and each call commits alone.
func (h *Handler) CloseAll(ctx context.Context, ids []string) error {
	for _, id := range ids {
		if err := h.app.Close(ctx, id); err != nil { // allowed: the loop drives the use case
			return err
		}
	}
	return nil
}
