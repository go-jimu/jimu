package worker

import (
	"context"

	"github.com/go-jimu/components/lifecycle"
)

var _ lifecycle.Runner = (*GoodRunner)(nil)

// GoodRunner implements only lifecycle.Runner.
type GoodRunner struct{} // allowed

// NewGoodRunner constructs GoodRunner without starting goroutines.
func NewGoodRunner() *GoodRunner {
	return &GoodRunner{} // allowed
}

// Run runs the loop.
func (*GoodRunner) Run(context.Context) error { return nil }

// Shutdown drains the loop.
func (*GoodRunner) Shutdown(context.Context) error { return nil }

// Hybrid implements both Service and Runner.
type Hybrid struct{} // want `Hybrid implements both lifecycle.Service and lifecycle.Runner`

// Start starts Hybrid.
func (*Hybrid) Start(context.Context) error { return nil }

// Run runs Hybrid.
func (*Hybrid) Run(context.Context) error { return nil }

// Shutdown stops Hybrid.
func (*Hybrid) Shutdown(context.Context) error { return nil }

// NewEagerRunner spawns a goroutine inside its constructor.
func NewEagerRunner() *GoodRunner {
	go func() {}() // want `NewEagerRunner starts a goroutine inside a lifecycle component constructor`
	return &GoodRunner{}
}
