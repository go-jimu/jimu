// Package application holds the order use cases.
package application

import (
	"context"

	"github.com/go-jimu/components/event"
	"github.com/go-jimu/components/transaction"

	"example.com/svc/internal/business/order/application/mutate"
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
	return a.orders.Save(ctx, order) // want `domain.Order is written a second time after Save`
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
		return a.orders.Save(ctx, order) // want `domain.Order is written a second time after Save`
	})
}

// PayRemoved changes the order after removing it, and saves it again.
func (a *Application) PayRemoved(ctx context.Context, order *domain.Order) error {
	if err := a.orders.Remove(ctx, order); err != nil {
		return err
	}
	if err := order.Pay(); err != nil { // want `domain.Order.Pay changes the aggregate after Remove`
		return err
	}
	return a.orders.Save(ctx, order) // want `domain.Order is written a second time after Remove`
}

// PayEach loads, changes and saves one order per turn of the loop.
func (a *Application) PayEach(ctx context.Context, ids []string) error {
	for _, id := range ids {
		order, err := a.orders.Get(ctx, id)
		if err != nil {
			return err
		}
		if err := order.Pay(); err != nil { // allowed: each turn loads its own aggregate
			return err
		}
		if err := a.orders.Save(ctx, order); err != nil { // allowed
			return err
		}
	}
	return nil
}

// PayAll changes and saves each order it is given.
func (a *Application) PayAll(ctx context.Context, orders []*domain.Order) error {
	for _, order := range orders {
		if err := order.Pay(); err != nil { // allowed: each turn takes the next aggregate
			return err
		}
		if err := a.orders.Save(ctx, order); err != nil { // allowed
			return err
		}
	}
	return nil
}

// PayAgain loads the order again before it retries a lost race.
func (a *Application) PayAgain(ctx context.Context, id string) error {
	order, err := a.orders.Get(ctx, id)
	if err != nil {
		return err
	}
	for range 3 {
		if err := order.Pay(); err != nil { // allowed: a retry changes the aggregate it loaded again
			return err
		}
		if err = a.orders.Save(ctx, order); err == nil { // allowed
			return nil
		}
		if order, err = a.orders.Get(ctx, id); err != nil {
			return err
		}
	}
	return err
}

// PayTwice changes and saves one loaded order on every turn.
func (a *Application) PayTwice(ctx context.Context, id string) error {
	order, err := a.orders.Get(ctx, id)
	if err != nil {
		return err
	}
	for range 2 {
		if err := order.Pay(); err != nil { // want `domain.Order.Pay changes the aggregate after Save`
			return err
		}
		if err := a.orders.Save(ctx, order); err != nil {
			return err
		}
	}
	return nil
}

// PayRetryInWithin reloads an outer variable captured by Within on each retry turn.
func (a *Application) PayRetryInWithin(ctx context.Context, id string) error {
	var order *domain.Order
	var err error
	for range 3 {
		order, err = a.orders.Get(ctx, id)
		if err != nil {
			return err
		}
		if err := order.Pay(); err != nil { // allowed: reloaded into the outer variable before each attempt
			return err
		}
		err = a.tx.Within(ctx, func(ctx context.Context) error {
			return a.orders.Save(ctx, order) // allowed
		})
		if err == nil {
			return nil
		}
	}
	return err
}

// PayMutateThroughHelper mutates a saved order through a cross-package helper.
func (a *Application) PayMutateThroughHelper(ctx context.Context, id string) error {
	order, err := a.orders.Get(ctx, id)
	if err != nil {
		return err
	}
	if err := a.orders.Save(ctx, order); err != nil {
		return err
	}
	mutate.RenameOrder(order) // want `mutate.RenameOrder changes domain.Order after Save`
	return nil
}
