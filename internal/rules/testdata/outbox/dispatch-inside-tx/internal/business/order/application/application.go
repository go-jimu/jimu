// Package application holds the order use cases.
package application

import (
	"context"

	"github.com/go-jimu/components/event"
	"github.com/go-jimu/components/event/outbox"
	"github.com/go-jimu/components/transaction"

	"example.com/svc/internal/business/order/domain"
)

var _ = outbox.MarkDone

// Application runs the order use cases.
type Application struct {
	tx         transaction.Transactor
	orders     domain.Repository
	dispatcher event.Dispatcher
}

// Pay saves and dispatches in one transaction.
func (a *Application) Pay(ctx context.Context, id string) error {
	order, err := a.orders.Get(ctx, id)
	if err != nil {
		return err
	}
	if err := order.Pay(); err != nil {
		return err
	}
	return a.tx.Within(ctx, func(ctx context.Context) error {
		if err := a.orders.Save(ctx, order); err != nil {
			return err
		}
		return a.dispatcher.DispatchAll(ctx, order.Events.Drain()) // allowed
	})
}

// Place dispatches after the transaction commits.
func (a *Application) Place(ctx context.Context, id string) error {
	order, err := domain.NewOrder(id)
	if err != nil {
		return err
	}
	if err := a.tx.Within(ctx, func(ctx context.Context) error { return a.orders.Save(ctx, order) }); err != nil {
		return err
	}
	return a.dispatcher.DispatchAll(ctx, order.Events.Drain()) // want `DispatchAll runs outside the transaction that writes the aggregate`
}

// Cancel saves before the transaction that dispatches.
func (a *Application) Cancel(ctx context.Context, id string) error {
	order, err := a.orders.Get(ctx, id)
	if err != nil {
		return err
	}
	if err := a.orders.Save(ctx, order); err != nil { // want `domain.Repository.Save runs outside the transaction that dispatches the aggregate's events`
		return err
	}
	return a.tx.Within(ctx, func(ctx context.Context) error {
		return a.dispatcher.DispatchAll(ctx, order.Events.Drain()) // want `DispatchAll runs outside the transaction that writes the aggregate`
	})
}

// Discard removes the order by its ID before the transaction that dispatches.
func (a *Application) Discard(ctx context.Context, order *domain.Order) error {
	if err := a.orders.Remove(ctx, order.ID); err != nil { // want `domain.Repository.Remove runs outside the transaction that dispatches the aggregate's events`
		return err
	}
	return a.tx.Within(ctx, func(ctx context.Context) error {
		return a.dispatcher.DispatchAll(ctx, order.Events.Drain()) // want `DispatchAll runs outside the transaction that writes the aggregate`
	})
}

func once(ctx context.Context, fn func(context.Context) error) error { return fn(ctx) }

// Refund saves and dispatches in a callback that a helper runs inside the transaction.
func (a *Application) Refund(ctx context.Context, id string) error {
	order, err := a.orders.Get(ctx, id)
	if err != nil {
		return err
	}
	return a.tx.Within(ctx, func(ctx context.Context) error {
		return once(ctx, func(ctx context.Context) error {
			if err := a.orders.Save(ctx, order); err != nil { // allowed
				return err
			}
			return a.dispatcher.DispatchAll(ctx, order.Events.Drain()) // allowed: the helper runs the callback with the transaction's context
		})
	})
}

// UnitOfWork restates the Transactor under its own method name.
type UnitOfWork interface {
	Within(ctx context.Context, fn func(ctx context.Context) error) error
}

// Atomic hides the transaction behind another name.
type Atomic interface {
	Atomically(ctx context.Context, fn func(ctx context.Context) error) error
}

// Ship saves and dispatches in a transaction opened through a restated Transactor.
func (a *Application) Ship(ctx context.Context, work UnitOfWork, order *domain.Order) error {
	return work.Within(ctx, func(ctx context.Context) error {
		if err := a.orders.Save(ctx, order); err != nil { // allowed: the interface restates Transactor.Within
			return err
		}
		return a.dispatcher.DispatchAll(ctx, order.Events.Drain())
	})
}

// Return saves and dispatches in a callback whose caller the rules cannot recognise.
func (a *Application) Return(ctx context.Context, atomic Atomic, order *domain.Order) error {
	return atomic.Atomically(ctx, func(ctx context.Context) error { // want `application.Atomic.Atomically runs the callback that writes the aggregate or dispatches its events, and is no transaction jimu lint recognises`
		if err := a.orders.Save(ctx, order); err != nil {
			return err
		}
		return a.dispatcher.DispatchAll(ctx, order.Events.Drain())
	})
}

// Events restates the Dispatcher.
type Events interface {
	DispatchAll(ctx context.Context, events []event.Event) error
}

// Reopen dispatches through a restated Dispatcher after the transaction commits.
func (a *Application) Reopen(ctx context.Context, events Events, order *domain.Order) error {
	if err := a.tx.Within(ctx, func(ctx context.Context) error { return a.orders.Save(ctx, order) }); err != nil {
		return err
	}
	return events.DispatchAll(ctx, order.Events.Drain()) // want `DispatchAll runs outside the transaction that writes the aggregate`
}

// DispatchBeforeSave dispatches events before saving the aggregate inside the same transaction.
func (a *Application) DispatchBeforeSave(ctx context.Context, id string) error {
	order, err := a.orders.Get(ctx, id)
	if err != nil {
		return err
	}
	return a.tx.Within(ctx, func(ctx context.Context) error {
		if err := a.dispatcher.DispatchAll(ctx, order.Events.Drain()); err != nil { // want `DispatchAll runs before Save in the transaction`
			return err
		}
		return a.orders.Save(ctx, order)
	})
}
