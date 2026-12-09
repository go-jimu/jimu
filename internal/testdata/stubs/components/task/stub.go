// Package task is a stub for jimu lint fixtures.
package task

import (
	"context"
	"log/slog"
)

// Stub keeps the package non-empty.
const Stub = 1

// Kind mirrors the components type.
type Kind string

// Definition mirrors the components type.
type Definition struct {
	Kind  Kind
	Queue string
}

// Task mirrors the components type.
type Task struct{}

// EnqueueOptions mirrors the components type.
type EnqueueOptions struct{}

// EnqueueOption mirrors the components type.
type EnqueueOption func(*EnqueueOptions)

// Enqueuer mirrors the components interface.
type Enqueuer interface {
	Enqueue(context.Context, Task, ...EnqueueOption) error
}

// HandleFunc mirrors the components type.
type HandleFunc func(context.Context, Task) error

// Middleware mirrors the components type.
type Middleware func(HandleFunc) HandleFunc

// Handler mirrors the components interface.
type Handler interface {
	Kind() Kind
	Handle(context.Context, Task) error
}

// Registrar mirrors the components interface.
type Registrar interface {
	Register(Handler) error
}

// SchemaRegistry mirrors the components type.
type SchemaRegistry struct{}

type handlerConfig struct{}

// HandlerOption mirrors the components type.
type HandlerOption func(*handlerConfig)

// WithMiddleware mirrors the components function.
func WithMiddleware(middleware ...Middleware) HandlerOption { return nil }

// Chain mirrors the components function.
func Chain(handler Handler, middleware ...Middleware) Handler { return handler }

// ChainFunc mirrors the components function.
func ChainFunc(fn HandleFunc, middleware ...Middleware) HandleFunc { return fn }

// Logging mirrors the components function.
func Logging(logger *slog.Logger) Middleware { return nil }

// Observing mirrors the components function.
func Observing(observer any) Middleware { return nil }

// Propagating mirrors the components function.
func Propagating(propagator any) Middleware { return nil }

// Recover mirrors the components function.
func Recover() Middleware { return nil }

// Bind mirrors the components function.
func Bind[T any](registry *SchemaRegistry, registrar Registrar, def Definition, fn func(context.Context, Task, *T) error, opts ...HandlerOption) error {
	return nil
}
