// Package outbox is a stub for jimu lint fixtures.
package outbox

import (
	"context"
	"errors"

	"github.com/go-jimu/components/event"
)

// Stub keeps the package non-empty.
const Stub = 1

// ErrPermanent mirrors the components sentinel.
var ErrPermanent = errors.New("permanent failure")

// Outbox mirrors the components type.
type Outbox struct{}

type handlerConfig struct{}

// HandlerOption mirrors the components type.
type HandlerOption func(*handlerConfig)

// Bind mirrors the components function.
func Bind[E event.Event](ob *Outbox, name string, fn func(context.Context, E) error, opts ...HandlerOption) error {
	return nil
}

// MarkDone mirrors the components function.
func MarkDone(ctx context.Context) error { return nil }

// Handler mirrors the components interface.
type Handler interface {
	Name() string
	Listening() []event.Kind
	Handle(ctx context.Context, e event.Event) error
}

// NewHandler mirrors the components function.
func NewHandler[E event.Event](name string, fn func(context.Context, E) error, opts ...HandlerOption) (Handler, error) {
	return nil, nil
}
