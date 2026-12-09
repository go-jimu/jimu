// Package event is a stub for jimu lint fixtures.
package event

import "context"

// Stub keeps the package non-empty.
const Stub = 1

// Kind names an event type.
type Kind string

// Event is a domain event.
type Event interface {
	Kind() Kind
}

// Dispatcher dispatches events.
type Dispatcher interface {
	Dispatch(ctx context.Context, ev Event) error
}

// Collection collects pending events.
type Collection interface {
	Add(ev Event)
}
