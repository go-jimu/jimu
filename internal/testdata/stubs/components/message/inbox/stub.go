// Package inbox is a stub for jimu lint fixtures.
package inbox

import (
	"context"

	"github.com/go-jimu/components/message"
)

// Stub keeps the package non-empty.
const Stub = 1

// Inbox is a stub inbox.
type Inbox struct{}

// Within runs fn once per consumer and message.
func (i *Inbox) Within(ctx context.Context, consumer, messageID string, fn func(context.Context) error) (bool, error) {
	return false, fn(ctx)
}

// JoinTx records the message in the caller's transaction.
func (i *Inbox) JoinTx(ctx context.Context, consumer, messageID string, fn func(context.Context) error) (bool, error) {
	return false, fn(ctx)
}

// Middleware deduplicates messages for consumer.
func (i *Inbox) Middleware(consumer string) message.Middleware { return nil }
