// Package runtime composes the shared runtime.
package runtime

import "go.uber.org/fx"

// Module provides the shared runtime.
var Module = fx.Module("internal.runtime")

// Lifecycle runs the runtimes.
var Lifecycle = fx.Module("internal.lifecycle")
