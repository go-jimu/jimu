// Package order wires the order context.
package order

import (
	"go.uber.org/fx"

	"example.com/svc/internal/business/order/application/reaction"
	"example.com/svc/internal/business/order/transport/http"
)

// Module wires the order context.
var Module = fx.Module(
	"business.order",
	fx.Provide(
		reaction.NewInvoicing, // allowed
		reaction.NewShipping,  // want `reaction.NewShipping is provided, and no fx.Invoke passes its handler to a registration function`
		http.NewHandler,       // allowed
		http.NewAdmin,         // want `http.NewAdmin is provided, and no fx.Invoke passes its handler`
		http.NewClock,         // allowed: a plain dependency implements no registration interface
		http.NewOrderClient,   // allowed: a generated client calls a service, though it has the methods of its handler
	),
	bindings,
)
