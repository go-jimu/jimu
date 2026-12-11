// Package messagebus runs the message consumer.
package messagebus

import "go.uber.org/fx"

// Module runs the consumer; the entry composes it.
var Module = fx.Module("internal.messagebus") // allowed
