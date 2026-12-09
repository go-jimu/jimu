// Package application holds the order use cases.
package application

import (
	"context"

	"github.com/go-jimu/components/event"
	"github.com/go-jimu/components/transaction"

	"example.com/svc/internal/business/order/domain"
)

// Application runs the order use cases.
type Application struct {
	tx         transaction.Transactor
	orders     domain.Repository
	dispatcher event.Dispatcher
}

// Pay changes the order, then saves it and reads it back.
func (a *Application) Pay(ctx context.Context, id string) (bool, error) {
	order, err := a.orders.Get(ctx, id)
	if err != nil {
		return false, err
	}
	if err := order.Pay(); err != nil {
		return false, err
	}
	err = a.tx.Within(ctx, func(ctx context.Context) error {
		if err := a.orders.Save(ctx, order); err != nil {
			return err
		}
		return a.dispatcher.DispatchAll(ctx, order.Events.Drain()) // allowed
	})
	return order.Paid(), err // allowed
}

// PayLate changes and saves the order again after saving it.
func (a *Application) PayLate(ctx context.Context, id string) error {
	order, err := a.orders.Get(ctx, id)
	if err != nil {
		return err
	}
	if err := a.orders.Save(ctx, order); err != nil {
		return err
	}
	if err := order.Validate(); err != nil { // allowed: Validate checks the invariants
		return err
	}
	order.Rename()                      // want `domain.Order.Rename changes the aggregate after Save`
	order.Audit(func(string) {})        // allowed: a value receiver reads a copy
	if err := order.Pay(); err != nil { // want `domain.Order.Pay changes the aggregate after Save`
		return err
	}
	order.Status = "paid"            // want `domain.Order changes a field after Save`
	return a.orders.Save(ctx, order) // want `domain.Order is saved a second time after Save`
}

// PayAfterCommit saves the order in a transaction, then changes and saves it again.
func (a *Application) PayAfterCommit(ctx context.Context, id string) error {
	order, err := a.orders.Get(ctx, id)
	if err != nil {
		return err
	}
	err = a.tx.Within(ctx, func(ctx context.Context) error {
		return a.orders.Save(ctx, order)
	})
	if err != nil {
		return err
	}
	if err := order.Validate(); err != nil { // allowed: Validate checks the invariants
		return err
	}
	if err := order.Pay(); err != nil { // want `domain.Order.Pay changes the aggregate after Save`
		return err
	}
	order.Status = "paid" // want `domain.Order changes a field after Save`
	return a.tx.Within(ctx, func(ctx context.Context) error {
		return a.orders.Save(ctx, order) // want `domain.Order is saved a second time after Save`
	})
}
