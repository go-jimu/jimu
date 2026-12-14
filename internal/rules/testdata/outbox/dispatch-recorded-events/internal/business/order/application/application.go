package application

import (
	"context"

	"github.com/go-jimu/components/event"
	"github.com/go-jimu/components/event/outbox"
	"github.com/go-jimu/components/transaction"

	"example.com/svc/internal/business/order/domain"
)

var _ = outbox.MarkDone

// Application runs order use cases.
type Application struct {
	tx         transaction.Transactor
	orders     domain.Repository
	dispatcher event.Dispatcher
}

// Place saves and dispatches the recorded event.
func (a *Application) Place(ctx context.Context, id string) error {
	order, err := domain.NewOrder(id)
	if err != nil {
		return err
	}
	return a.tx.Within(ctx, func(ctx context.Context) error {
		if err := a.orders.Save(ctx, order); err != nil { // allowed
			return err
		}
		return a.dispatcher.DispatchAll(ctx, order.Events.Drain())
	})
}

// Rename updates an order without recording any event.
func (a *Application) Rename(ctx context.Context, id, name string) error {
	order, err := a.orders.Get(ctx, id)
	if err != nil {
		return err
	}
	order.Rename(name)
	return a.tx.Within(ctx, func(ctx context.Context) error {
		return a.orders.Save(ctx, order) // allowed: Rename records no events
	})
}

// PlaceDropped saves an order whose constructor recorded an event without dispatching it.
func (a *Application) PlaceDropped(ctx context.Context, id string) error {
	order, err := domain.NewOrder(id)
	if err != nil {
		return err
	}
	return a.tx.Within(ctx, func(ctx context.Context) error {
		return a.orders.Save(ctx, order) // want `domain.Order is saved after recording Domain Events without dispatching them`
	})
}

// PlaceReturningEvents saves an order and hands its drained events back to its caller.
func (a *Application) PlaceReturningEvents(ctx context.Context, id string) ([]event.Event, error) {
	order, err := domain.NewOrder(id)
	if err != nil {
		return nil, err
	}
	if err := a.orders.Save(ctx, order); err != nil { // allowed: caller receives the drained events
		return nil, err
	}
	return order.Events.Drain(), nil
}
