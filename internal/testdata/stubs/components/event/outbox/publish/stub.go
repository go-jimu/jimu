// Package publish is a stub for jimu lint fixtures.
package publish

import (
	"context"
	"time"

	"github.com/go-jimu/components/event"
	"github.com/go-jimu/components/event/outbox"
	"github.com/go-jimu/components/message"
)

// Stub keeps the package non-empty.
const Stub = 1

// Outgoing is a translated message.
type Outgoing struct {
	OccurredAt time.Time
	Payload    any
}

// Bind binds a publishing handler.
func Bind[E event.Event](ob *outbox.Outbox, name string, pub message.Publisher, translate func(context.Context, E) (Outgoing, error)) error {
	return nil
}
