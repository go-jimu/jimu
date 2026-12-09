// Package refund wires the refund context.
package refund // allowed

import "go.uber.org/fx"

// Module wires the refund context.
var Module = fx.Module("business.refund") // allowed: internal/app composes it, and cmd/server runs internal/app
