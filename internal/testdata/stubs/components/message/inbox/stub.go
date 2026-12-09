// Package inbox is a stub for jimu lint fixtures.
package inbox

import (
	"context"

	"github.com/go-jimu/components/message"
)

// Stub keeps the package non-empty.
const Stub = 1

// Inbox mirrors the components type.
type Inbox struct{}

// Within mirrors the components method.
func (i *Inbox) Within(ctx context.Context, consumer, messageID string, fn func(context.Context) error) (bool, error) {
	return false, fn(ctx)
}

// JoinTx mirrors the components method.
func (i *Inbox) JoinTx(ctx context.Context, consumer, messageID string, fn func(context.Context) error) (bool, error) {
	return false, fn(ctx)
}

// Middleware mirrors the components method.
func (i *Inbox) Middleware(consumer string) message.Middleware { return nil }
