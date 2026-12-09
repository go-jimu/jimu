// Package message is a stub for jimu lint fixtures.
package message

import (
	"context"
	"errors"
	"log/slog"
)

// Stub keeps the package non-empty.
const Stub = 1

// ErrPermanent mirrors the components sentinel.
var ErrPermanent = errors.New("permanent failure")

// Kind mirrors the components type.
type Kind string

// Message mirrors the components type.
type Message struct{}

// ID returns the message ID.
func (m Message) ID() string { return "" }

// Publisher mirrors the components interface.
type Publisher interface {
	Publish(context.Context, Message) error
}

// HandleFunc mirrors the components type.
type HandleFunc func(context.Context, Message) error

// Middleware mirrors the components type.
type Middleware func(next HandleFunc) HandleFunc

// Handler mirrors the components interface.
type Handler interface {
	Listening() []Kind
	Handle(context.Context, Message) error
}

// Subscriber mirrors the components interface.
type Subscriber interface {
	Subscribe(Handler) error
}

// PayloadRegistry mirrors the components type.
type PayloadRegistry struct{}

type handlerConfig struct{}

// HandlerOption mirrors the components type.
type HandlerOption func(*handlerConfig)

// WithKind mirrors the components function.
func WithKind(kind Kind) HandlerOption { return nil }

// WithMiddleware mirrors the components function.
func WithMiddleware(middleware ...Middleware) HandlerOption { return nil }

// Chain mirrors the components function.
func Chain(handler Handler, middleware ...Middleware) Handler { return handler }

// Logging mirrors the components function.
func Logging(logger *slog.Logger) Middleware { return nil }

// Observing mirrors the components function.
func Observing(observer any) Middleware { return nil }

// Propagating mirrors the components function.
func Propagating(propagator any) Middleware { return nil }

// Bind mirrors the components function.
func Bind[P any](registry *PayloadRegistry, subscriber Subscriber, fn func(context.Context, Message, P) error, opts ...HandlerOption) error {
	return nil
}
