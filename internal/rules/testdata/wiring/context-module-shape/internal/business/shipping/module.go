// Package shipping wires the shipping context.
package shipping // want `context shipping has no shipping.go`

import "go.uber.org/fx"

// Module wires the shipping context.
var Module = fx.Module("business.shipping")
