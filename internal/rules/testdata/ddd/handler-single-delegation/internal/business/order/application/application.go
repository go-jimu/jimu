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
