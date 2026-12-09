// Package pkg composes the shared runtime.
package pkg

import "go.uber.org/fx"

// Module provides the shared runtime.
var Module = fx.Module("internal.pkg")

// Lifecycle runs the runtimes.
var Lifecycle = fx.Module("internal.lifecycle")
