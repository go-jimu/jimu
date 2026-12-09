// Package billing wires the billing context.
package billing // want `the root package of context billing declares no fx.Module named business.billing`

import "go.uber.org/fx"

// Module wires the billing context under the wrong name.
var Module = fx.Module("billing")
