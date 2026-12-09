// Package delivery wires the delivery context.
package delivery

import "go.uber.org/fx"

// Wiring wires the delivery context under a name the entry never composes.
var Wiring = fx.Module("business.delivery") // want `the root package of context delivery holds fx.Module named business.delivery in Wiring.*Rename Wiring to Module`
