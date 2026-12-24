// Package fx is a stub for jimu lint fixtures.
package fx

import "go.uber.org/fx/dig"

// Stub keeps the package non-empty.
const Stub = 1

// Option mirrors the fx interface.
type Option interface{ apply() }

type option struct{}

func (option) apply() {}

// In mirrors the fx type, an alias of a dig type.
type In = dig.In

// Out mirrors the fx type, an alias of a dig type.
type Out = dig.Out

// App mirrors the fx type.
type App struct{}

// Run runs the application.
func (a *App) Run() {}

// Module mirrors the fx function.
func Module(name string, opts ...Option) Option { return option{} }

// Provide mirrors the fx function.
func Provide(constructors ...any) Option { return option{} }

// Invoke mirrors the fx function.
func Invoke(funcs ...any) Option { return option{} }

// Supply mirrors the fx function.
func Supply(values ...any) Option { return option{} }

// Options mirrors the fx function.
func Options(opts ...Option) Option { return option{} }

// New mirrors the fx function.
func New(opts ...Option) *App { return &App{} }

// Annotation mirrors the fx interface.
type Annotation interface{ annotation() }

type annotation struct{}

func (annotation) annotation() {}

// Annotate mirrors the fx function.
func Annotate(t any, anns ...Annotation) any { return t }

// As mirrors the fx function.
func As(interfaces ...any) Annotation { return annotation{} }

// Self mirrors the fx function.
func Self() any { return nil }

// Decorate mirrors the fx function.
func Decorate(decorators ...any) Option { return option{} }
