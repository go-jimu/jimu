// Package order wires the order context.
package order

import (
	"github.com/go-jimu/components/event/outbox"
	"go.uber.org/fx"

	"example.com/svc/internal/business/order/application/eventhandler"
	"example.com/svc/internal/business/order/transport/connectrpc"
)

// Module wires the order context.
var Module = fx.Module(
	"business.order",
	fx.Provide(
		eventhandler.NewInvoicing, // allowed
		eventhandler.NewShipping,  // want `eventhandler.NewShipping is provided, and no fx.Invoke passes its handler to a registration function`
		connectrpc.NewHandler,     // allowed
	),
	fx.Invoke(func(relay *outbox.Outbox, invoicing *eventhandler.Invoicing) error {
		return outbox.Bind(relay, invoicing.Name(), invoicing.Handle)
	}),
	fx.Invoke(register),
)

func register(handler connectrpc.OrderServiceHandler) {
	connectrpc.RegisterOrderServiceHandler(handler)
}
