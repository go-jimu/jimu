package order

import (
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
	fx.Invoke(func(payloads *message.PayloadRegistry, sub message.Subscriber, payments *consumer.Payments) error {
		return message.Bind(payloads, sub, payments.Handle)
	}),
	fx.Invoke(func(schemas *task.SchemaRegistry, registrar task.Registrar, reminders *consumer.Reminders) error {
		return task.Bind(schemas, registrar, task.Definition{}, reminders.Handle)
	}),
	fx.Invoke(register),
)

func register(handler *http.Handler) {
	orderv1connect.RegisterOrderServiceHandler(handler)
}
