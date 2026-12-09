// Package application holds the order use cases.
package application

import (
	"context"
	"io"
)

// Billing charges orders.
type Billing interface {
	Charge(ctx context.Context, orderID string) error // allowed
}

// Notifier notifies customers.
type Notifier interface {
	Notify(ctx context.Context, orderID string) error
	Close() error // want `port Notifier declares Close`
}

// Archive stores receipts.
type Archive interface { // want `port Archive declares Close`
	io.Closer
	Store(ctx context.Context, receipt []byte) error
}

// Updates subscribes to order updates.
type Updates interface {
	Subscribe(ctx context.Context, orderID string) (Subscription, error) // allowed
}

// Subscription is the handle Updates.Subscribe returns.
type Subscription interface {
	Next(ctx context.Context) (string, error)
	Close() error    // allowed: a handle a port method returns may have Close
	Shutdown() error // want `port Subscription declares Shutdown`
}
