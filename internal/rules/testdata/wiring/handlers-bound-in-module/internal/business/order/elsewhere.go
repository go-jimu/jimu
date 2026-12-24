package order

import (
	"github.com/go-jimu/components/message"
	"go.uber.org/fx"

	"example.com/svc/internal/business/order/application"
	"example.com/svc/internal/business/order/infrastructure"
	"example.com/svc/internal/business/order/transport/consumer"
	"example.com/svc/internal/business/order/transport/taskhandler"
	"example.com/svc/internal/pkg/messagebus"
)

var elsewhere = fx.Options(
	fx.Provide(
		infrastructure.NewWarehouseNotifier,                                                 // allowed: a Port the application calls
		fx.Annotate(infrastructure.NewWarehouse, fx.As(new(application.WarehouseNotifier))), // allowed: the adapter of a Port
		infrastructure.NewProjector,                                                         // want `infrastructure.NewProjector is provided, and no fx.Invoke passes its handler`
		taskhandler.NewSweep,                                                                // allowed: fx.Invoke runs the Bind of its package
		taskhandler.NewArchive,                                                              // allowed: the registration function takes it in an fx.In struct
		consumer.NewArrivals,                                                                // allowed: the function handed to messagebus.Handlers binds it
		consumer.NewReturns,                                                                 // want `consumer.NewReturns is provided, and no fx.Invoke passes its handler`
		newStock,                                                                            // allowed: a plain dependency
		consumer.NewLosses,                                                                  // want `consumer.NewLosses is provided, and no fx.Invoke passes its handler`
		newCounts,                                                                           // want `order.newCounts is provided, and no fx.Invoke passes its handler`
	),
	fx.Invoke(taskhandler.Bind, taskhandler.RegisterArchive),
	fx.Invoke(registerStock),
	messagebus.Handlers(func(payloads *message.PayloadRegistry, arrivals *consumer.Arrivals) messagebus.Binding {
		return func(subscriber message.Subscriber) error {
			return message.Bind(payloads, subscriber, arrivals.Handle)
		}
	}),
)

// stock calls a handler in place of having it bound.
type stock struct{ returns *consumer.Returns }

func newStock(returns *consumer.Returns) *stock { return &stock{returns: returns} }

// stockIn holds a handler that registerStock leaves out.
type stockIn struct {
	fx.In
	Payloads   *message.PayloadRegistry
	Subscriber message.Subscriber
	Payments   *consumer.Payments
	Losses     *consumer.Losses
}

func registerStock(in stockIn) error {
	return message.Bind(in.Payloads, in.Subscriber, in.Payments.Handle)
}

type countsOut struct {
	fx.Out
	Counts *consumer.Counts
}

func newCounts() countsOut { return countsOut{Counts: &consumer.Counts{}} }
