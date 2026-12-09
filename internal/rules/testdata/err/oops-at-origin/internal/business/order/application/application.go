// Package application holds the order use cases.
package application

import (
	"context"
	"io"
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
		return nil, err // allowed: parseID wrapped it where it was taken over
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
	id, err := strconv.Atoi(raw)
	if err != nil {
		return 0, oops.With("id", raw).Wrap(err) // allowed
	}
	return id, nil
}

func parseCount(raw string) (int, error) {
	return strconv.Atoi(raw) // want `parseCount returns the error strconv.Atoi returns without oops`
}

func parseLimit(raw string) (int, error) {
	n, err := strconv.ParseInt(raw, 10, 32)
	if err != nil {
		return 0, err // want `parseLimit returns the error strconv.ParseInt returns without oops`
	}
	return int(n), nil
}

type countingReader struct {
	r io.Reader
	n int
}

// Read counts the bytes it passes through.
func (c *countingReader) Read(p []byte) (int, error) {
	n, err := c.r.Read(p)
	c.n += n
	return n, err // allowed: a delegating Read keeps io.EOF comparable
}

func unwrapCause(err error) error {
	if u, ok := err.(interface{ Unwrap() error }); ok {
		return u.Unwrap() // allowed: unwrapping passes an error through
	}
	return err
}
