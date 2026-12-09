// Package shipping wires the shipping context.
package shipping // allowed: any file of the root package declares the module

import "go.uber.org/fx"

// Module wires the shipping context.
var Module = fx.Module("business.shipping") // global `internal/business/shipping.Module is composed by no entry under cmd`
