package order

import (
	"context"

	"github.com/go-jimu/components/event"
	"github.com/go-jimu/components/event/outbox"
	"github.com/go-jimu/components/message"
	"github.com/go-jimu/components/task"
	"go.uber.org/fx"

	"example.com/svc/gen/orderv1connect"
	"example.com/svc/internal/business/order/application/reaction"
	"example.com/svc/internal/business/order/transport/consumer"
	"example.com/svc/internal/business/order/transport/http"
)

var bindings = fx.Options(
	fx.Invoke(func(relay *outbox.Outbox, invoicing *reaction.Invoicing) error {
		return outbox.Bind(relay, invoicing.Name(), invoicing.Handle)
	}),
	fx.Invoke(func(relay *outbox.Outbox, receipts *reaction.Receipts) error {
		adapter := reaction.NewReceiptAdapter(receipts)
		return bindEvent(relay, "order.receipts", adapter.Handle)
	}),
	fx.Invoke(func(payloads *message.PayloadRegistry, sub message.Subscriber, payments *consumer.Payments) error {
		return message.Bind(payloads, sub, payments.Handle)
	}),
	fx.Invoke(func(schemas *task.SchemaRegistry, registrar task.Registrar, reminders *consumer.Reminders) error {
		return task.Bind(schemas, registrar, task.Definition{}, reminders.Handle)
	}),
	fx.Invoke(register),
	fx.Invoke(registerInterface),
	fx.Invoke(registerBundle),
)

func register(handler *http.Handler) {
	orderv1connect.RegisterOrderServiceHandler(handler)
}

func registerInterface(handler orderv1connect.OrderServiceHandler) {
	orderv1connect.RegisterOrderServiceHandler(handler)
}

type bundleIn struct {
	fx.In
	Handler *http.Handler
}

func registerBundle(in bundleIn) {
	registerHelper(in.Handler)
}

func registerHelper(handler *http.Handler) {
	orderv1connect.RegisterOrderServiceHandler(handler)
}

func bindEvent[E event.Event](relay *outbox.Outbox, name string, handle func(context.Context, E) error) error {
	return outbox.Bind(relay, name, handle)
}
