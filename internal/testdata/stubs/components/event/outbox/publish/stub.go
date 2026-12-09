// Package publish is a stub for jimu lint fixtures.
package publish

import (
	"time"

	"github.com/go-jimu/components/event"
	"github.com/go-jimu/components/event/outbox"
	"github.com/go-jimu/components/message"
)

// Stub keeps the package non-empty.
const Stub = 1

// Outgoing mirrors the components type.
type Outgoing struct {
	FactID     string
	Kind       message.Kind
	Payload    any
	Key        string
	OccurredAt time.Time
	Headers    map[string]string
}

// Bind mirrors the components function.
func Bind[E event.Event](ob *outbox.Outbox, name string, pub message.Publisher, translate func(E) Outgoing, opts ...outbox.HandlerOption) error {
	return nil
}
