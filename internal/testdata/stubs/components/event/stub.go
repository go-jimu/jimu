// Package event is a stub for jimu lint fixtures.
package event

import "context"

// Stub keeps the package non-empty.
const Stub = 1

// Kind mirrors the components type.
type Kind string

// Event mirrors the components interface.
type Event interface {
	Kind() Kind
}

// Dispatcher mirrors the components interface.
type Dispatcher interface {
	Dispatch(context.Context, Event) error
	DispatchAll(context.Context, []Event) error
}

// Collection mirrors the components interface.
type Collection interface {
	Add(Event)
	Drain() []Event
	Len() int
}

// Events mirrors the components type.
type Events struct {
	pending []Event
}

// Add records e.
func (c *Events) Add(e Event) { c.pending = append(c.pending, e) }

// Drain returns the pending events.
func (c *Events) Drain() []Event { return c.pending }

// Len returns the number of pending events.
func (c *Events) Len() int { return len(c.pending) }

// NewCollection returns an empty Collection.
func NewCollection() Collection { return &Events{} }

// Handler mirrors the components interface.
type Handler interface {
	Listening() []Kind
	Handle(context.Context, Event)
}

// Subscriber mirrors the components interface.
type Subscriber interface {
	Subscribe(Handler) error
}

// Bind mirrors the components function.
func Bind[E Event](sub Subscriber, fn func(context.Context, E)) error { return nil }
