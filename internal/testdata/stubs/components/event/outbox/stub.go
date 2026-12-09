// Package outbox is a stub for jimu lint fixtures.
package outbox

import (
	"context"

	"github.com/go-jimu/components/event"
)

// Stub keeps the package non-empty.
const Stub = 1

// Outbox is a stub outbox.
type Outbox struct{}

// Handler is a stub handler.
type Handler interface {
	Name() string
}

// HandlerOption is a stub option.
type HandlerOption func()

// Bind binds a must-run handler.
func Bind[E event.Event](ob *Outbox, name string, fn func(context.Context, E) error, opts ...HandlerOption) error {
	return nil
}

// NewHandler creates a named handler.
func NewHandler[E event.Event](name string, fn func(context.Context, E) error, opts ...HandlerOption) (Handler, error) {
	return nil, nil
}

// MarkDone marks the delivery done.
func MarkDone(ctx context.Context) error { return nil }
