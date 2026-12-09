// Package eventhandler reacts to order events.
package eventhandler

import (
	"context"
	"log/slog"

	"github.com/go-jimu/components/event"
	"github.com/go-jimu/components/logging"

	"example.com/svc/internal/business/order/domain"
)

// Counter counts placed orders.
type Counter struct {
	logger *slog.Logger
	store  func(context.Context) error
}

// Bind binds the best-effort handlers.
func Bind(sub event.Subscriber, c *Counter) error {
	if err := event.Bind(sub, c.Count); err != nil {
		return err
	}
	return event.Bind(sub, c.CountQuietly)
}

// Count logs a failed count.
func (c *Counter) Count(ctx context.Context, placed domain.OrderPlaced) {
	if err := c.store(ctx); err != nil {
		c.logger.ErrorContext(ctx, "count failed", logging.Error(err)) // allowed
	}
}

// CountQuietly drops a failed count.
func (c *Counter) CountQuietly(ctx context.Context, placed domain.OrderPlaced) {
	if err := c.store(ctx); err != nil { // want `the best-effort handler CountQuietly drops this error`
		return
	}
}

// Recount logs the error it also returns.
func (c *Counter) Recount(ctx context.Context) error {
	err := c.store(ctx)
	if err != nil {
		c.logger.ErrorContext(ctx, "recount failed", logging.Error(err)) // want `the error is logged and also returned`
		return err
	}
	return nil
}
