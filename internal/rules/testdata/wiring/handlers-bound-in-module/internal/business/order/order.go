// Package order wires the order context.
package order

import (
	"go.uber.org/fx"

	"example.com/svc/gen/orderv1connect"
	"example.com/svc/internal/business/order/application/reaction"
	"example.com/svc/internal/business/order/transport/consumer"
	"example.com/svc/internal/business/order/transport/http"
)

type bundleOut struct {
	fx.Out
	Handler *http.Handler
}

func newBundle() bundleOut { return bundleOut{} }

// Module wires the order context.
var Module = fx.Module(
	"business.order",
	fx.Provide(
		reaction.NewInvoicing, // allowed
		reaction.NewShipping,  // want `reaction.NewShipping is provided, and no fx.Invoke passes its handler to a registration function`
		http.NewHandler,       // allowed
		http.NewAdmin,         // want `http.NewAdmin is provided, and no fx.Invoke passes its handler`
		http.NewClock,         // allowed: a plain dependency implements no registration interface
		consumer.NewPayments,  // allowed: message.Bind takes its Handle
		consumer.NewRefunds,   // want `consumer.NewRefunds is provided, and no fx.Invoke passes its handler`
		consumer.NewReminders, // allowed: task.Bind takes its Handle
		consumer.NewExpiries,  // want `consumer.NewExpiries is provided, and no fx.Invoke passes its handler`
		http.NewOrderClient,   // allowed: a generated client calls a service, though it has the methods of its handler
		fx.Annotate(http.NewHandler, fx.As(new(orderv1connect.OrderServiceHandler))), // allowed: bound through the interface via fx.As
		fx.Annotate(reaction.NewReceipts, fx.As(fx.Self())),                         // allowed: wrapped locally and registered via generic bind helper
		newBundle, // allowed: fx.Out field bound via fx.In helper
	),
	bindings,
	elsewhere,
)
