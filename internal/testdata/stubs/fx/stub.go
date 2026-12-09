// Package fx is a stub for jimu lint fixtures.
package fx

// Stub keeps the package non-empty.
const Stub = 1

// Option mirrors the fx interface.
type Option interface{ apply() }

type option struct{}

func (option) apply() {}

// In mirrors the fx type.
type In struct{}

// Out mirrors the fx type.
type Out struct{}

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
