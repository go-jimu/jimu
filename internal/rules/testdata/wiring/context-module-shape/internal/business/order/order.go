// Package order wires the order context.
package order // allowed

import "go.uber.org/fx"

// Module wires the order context.
var Module = fx.Module("business.order") // allowed: cmd/server composes it

// Again wires the order context a second time.
var Again = fx.Module("business.order") // want `the root package of context order declares a second fx.Module named business.order`
