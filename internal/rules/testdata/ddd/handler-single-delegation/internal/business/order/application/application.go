// Package application holds the order use cases.
package application

import "context"

// Application runs the order use cases.
type Application struct{}

// Pay pays an order.
func (a *Application) Pay(ctx context.Context, id string) error { return nil }

// Ship ships an order.
func (a *Application) Ship(ctx context.Context, id string) error { return nil }

// Receipt is a use case's result.
type Receipt struct{ ID string }

// Label formats the receipt.
func (r Receipt) Label() string { return r.ID }

// PayOrder is the command of PayOrder.
type PayOrder struct{ ID string }

// Validate checks the command's fields.
func (c *PayOrder) Validate() error { return nil }

// PayOrder pays an order from a command.
func (a *Application) PayOrder(ctx context.Context, cmd *PayOrder) error { return nil }

// NotFoundError reports a missing order.
type NotFoundError struct{ ID string }

// Error describes the missing order.
func (e *NotFoundError) Error() string { return "order " + e.ID + " not found" }

// Code is the protocol status of the error.
func (e *NotFoundError) Code() int { return 5 }

// QuoteResult is the result of Quote.
type QuoteResult struct{ token string }

// Token returns the quote's token.
func (r *QuoteResult) Token() string { return r.token }

// Quote prices an order.
func (a *Application) Quote(ctx context.Context, id string) (*QuoteResult, error) { return nil, nil }
