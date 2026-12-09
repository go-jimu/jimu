// Package application holds the order use cases.
package application

import (
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"strconv"

	"github.com/samber/oops"
	"golang.org/x/sync/errgroup"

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

// ErrInvalidID is the sentinel the domain returns.
var ErrInvalidID = errors.New("invalid id")

func classify(err error) error {
	return fmt.Errorf("%w: %w", io.ErrUnexpectedEOF, err) // allowed: %w combines errors the operands carry
}

func joinAll(a, b error) error {
	return errors.Join(a, b) // allowed: errors.Join combines errors the operands carry
}

func sentinel() error {
	return ErrInvalidID // allowed: a package-level sentinel returned as it is
}

func inline(id string) error {
	return fmt.Errorf("order %s is invalid", id) // want `inline returns the error fmt.Errorf returns without oops`
}

func created() error {
	return errors.New("order missing") // want `created returns the error errors.New returns without oops`
}

func decode(token string) ([]byte, error) {
	return base64.StdEncoding.DecodeString(token) // want `decode returns the error base64.Encoding.DecodeString returns without oops`
}

func cancelled(ctx context.Context) error {
	return ctx.Err() // want `cancelled returns the error context.Context.Err returns without oops`
}

// Close releases what c holds.
func Close(c io.Closer) error {
	return c.Close() // want `Close returns the error io\.Closer\.Close returns without oops`
}

func readID(raw string) (string, error) {
	id, err := domain.ParseID(raw)
	if err != nil {
		return "", oops.With("raw", raw).Wrap(err) // allowed: domain.ParseID returns a sentinel, so this wrap is the first
	}
	return id, nil
}

func restore(id string) (*domain.Order, error) {
	order, err := domain.Restore(id)
	if err != nil {
		return nil, oops.Wrap(err) // global `oops.Wrap wraps the error domain.Restore already returns`
	}
	return order, nil
}

func both(first, second func() error) error {
	var group errgroup.Group
	group.Go(first)
	group.Go(second)
	return group.Wait() // allowed: Wait passes up the first error the group's functions return
}
