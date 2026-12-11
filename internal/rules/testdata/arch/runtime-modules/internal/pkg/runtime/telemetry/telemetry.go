// Package telemetry sets up tracing.
package telemetry

import "go.uber.org/fx"

// Tracer traces requests.
type Tracer struct{}

// NewTracer returns a tracer.
func NewTracer() *Tracer { return &Tracer{} }

// Module provides the tracer; runtime.Module composes it.
var Module = fx.Module("internal.telemetry", fx.Provide(NewTracer)) // allowed: composed through runtime.Module
