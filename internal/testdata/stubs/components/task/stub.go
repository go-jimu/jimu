// Package task is a stub for jimu lint fixtures.
package task

import (
	"context"
	"log/slog"
	"time"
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

// Option mirrors the components type.
type Option func(*Task)

// Schedule mirrors the components type.
type Schedule struct{}

// Periodic mirrors the components type.
type Periodic struct{}

// ExecutionInfo mirrors the components type.
type ExecutionInfo struct {
	TaskID     string
	RetryCount int
}

// New mirrors the components function.
func New(def Definition, payload []byte, opts ...Option) (Task, error) { return Task{}, nil }

// NewJSON mirrors the components function.
func NewJSON(def Definition, payload any, opts ...Option) (Task, error) { return Task{}, nil }

// NewProto mirrors the components function.
func NewProto(def Definition, payload any, opts ...Option) (Task, error) { return Task{}, nil }

// NewEncoded mirrors the components function.
func NewEncoded(def Definition, codecName string, payload any, opts ...Option) (Task, error) {
	return Task{}, nil
}

// New mirrors the components method.
func (r *SchemaRegistry) New(codecName string, payload any, opts ...Option) (Task, error) {
	return Task{}, nil
}

// NewJSON mirrors the components method.
func (r *SchemaRegistry) NewJSON(payload any, opts ...Option) (Task, error) { return Task{}, nil }

// NewProto mirrors the components method.
func (r *SchemaRegistry) NewProto(payload any, opts ...Option) (Task, error) { return Task{}, nil }

// WithID mirrors the components function.
func WithID(id string) Option { return nil }

// WithProcessAt mirrors the components function.
func WithProcessAt(t time.Time) EnqueueOption { return nil }

// WithDeadline mirrors the components function.
func WithDeadline(t time.Time) EnqueueOption { return nil }

// WithMaxRetry mirrors the components function.
func WithMaxRetry(n int) EnqueueOption { return nil }

// NewPeriodic mirrors the components function.
func NewPeriodic(name string, schedule Schedule, t Task, opts ...EnqueueOption) (Periodic, error) {
	return Periodic{}, nil
}

// ExecutionInfoFromContext mirrors the components function.
func ExecutionInfoFromContext(ctx context.Context) (ExecutionInfo, bool) {
	return ExecutionInfo{}, false
}
