// Package eventhandler reacts to order events.
package eventhandler

import (
	"context"
	"errors"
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

var errBehind = errors.New("the view is behind")

// Settle handles a tolerated error by logging it and passes every other error up.
func (c *Counter) Settle(ctx context.Context, err error) error {
	if errors.Is(err, errBehind) {
		c.logger.WarnContext(ctx, "the view catches up later", logging.Error(err)) // allowed: this path handles the error and returns nil
		return nil
	}
	return err
}

// Retry logs each failed attempt and returns the last error.
func (c *Counter) Retry(ctx context.Context) error {
	var err error
	for range 3 {
		if err = c.store(ctx); err == nil {
			return nil
		}
		c.logger.WarnContext(ctx, "attempt failed", logging.Error(err)) // allowed: the returned error is the last attempt's, a value the loop joins
	}
	return err
}

// Wrapped logs the error and returns it wrapped on the same path.
func (c *Counter) Wrapped(ctx context.Context) error {
	err := c.store(ctx)
	if err != nil {
		c.logger.ErrorContext(ctx, "store failed", logging.Error(err)) // want `the error is logged and also returned`
	}
	return wrap(err)
}

// DeepWrapped logs the error and returns it through two wrapping layers.
func (c *Counter) DeepWrapped(ctx context.Context) error {
	err := c.store(ctx)
	if err != nil {
		c.logger.ErrorContext(ctx, "store failed", logging.Error(err)) // want `the error is logged and also returned`
		wrapped := wrap(err)
		return wrap(wrapped)
	}
	return nil
}

func wrap(err error) error { return err }

// Sanitize logs the internal error and returns a non-error outcome with nil error.
func (c *Counter) Sanitize(ctx context.Context) (string, error) {
	err := c.store(ctx)
	if err != nil {
		c.logger.WarnContext(ctx, "store unreachable", logging.Error(err)) // allowed: returns nil error and only maps err to a non-error status
		return classify(err), nil
	}
	return "ok", nil
}

func classify(err error) string {
	if errors.Is(err, errBehind) {
		return "behind"
	}
	return "unavailable"
}
