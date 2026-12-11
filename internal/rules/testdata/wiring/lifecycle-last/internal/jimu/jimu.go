// Package jimu composes the shared runtime.
package jimu

import "go.uber.org/fx"

// Module provides the shared runtime.
var Module = fx.Module("internal.jimu")

// Lifecycle runs the runtimes.
var Lifecycle = fx.Module("internal.lifecycle")
