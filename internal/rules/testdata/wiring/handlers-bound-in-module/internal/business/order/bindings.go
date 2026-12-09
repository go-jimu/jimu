package order

import (
	"github.com/go-jimu/components/event/outbox"
	"go.uber.org/fx"

	"example.com/svc/gen/orderv1connect"
	"example.com/svc/internal/business/order/application/reaction"
	"example.com/svc/internal/business/order/transport/http"
)

var bindings = fx.Options(
	fx.Invoke(func(relay *outbox.Outbox, invoicing *reaction.Invoicing) error {
		return outbox.Bind(relay, invoicing.Name(), invoicing.Handle)
	}),
	fx.Invoke(register),
)

func register(handler *http.Handler) {
	orderv1connect.RegisterOrderServiceHandler(handler)
}
