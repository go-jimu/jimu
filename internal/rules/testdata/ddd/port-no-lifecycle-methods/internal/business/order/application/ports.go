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
