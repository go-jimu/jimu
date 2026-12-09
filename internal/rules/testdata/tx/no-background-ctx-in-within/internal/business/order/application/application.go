// Package application holds the order use cases.
package application

import (
	"context"
	"log/slog"

	"github.com/go-jimu/components/event"
	"github.com/go-jimu/components/transaction"

	"example.com/svc/internal/business/order/domain"
)

type traceKey struct{}

// Application runs the order use cases.
type Application struct {
	tx         transaction.Transactor
	orders     domain.Repository
	dispatcher event.Dispatcher
}

// Pay passes the callback's ctx, and a ctx derived from it, to the writes.
func (a *Application) Pay(ctx context.Context, id string) error {
	order, err := a.orders.Get(ctx, id)
	if err != nil {
		return err
	}
	if err := order.Pay(); err != nil {
		return err
	}
	return a.tx.Within(ctx, func(txCtx context.Context) error {
		if err := a.orders.Save(txCtx, order); err != nil { // allowed
			return err
		}
		traced := context.WithValue(txCtx, traceKey{}, id)
		return a.dispatcher.DispatchAll(traced, order.Events.Drain()) // allowed
	})
}

// PayWithOuterCtx hands the writes contexts that carry no transaction.
func (a *Application) PayWithOuterCtx(ctx context.Context, id string) error {
	order, err := a.orders.Get(ctx, id)
	if err != nil {
		return err
	}
	if err := order.Pay(); err != nil {
		return err
	}
	return a.tx.Within(ctx, func(context.Context) error {
		if err := a.orders.Save(context.Background(), order); err != nil { // want `domain.Repository.Save inside a transaction callback gets context.Background\(\) or TODO\(\)`
			return err
		}
		return a.dispatcher.DispatchAll(ctx, order.Events.Drain()) // want `event.Dispatcher.DispatchAll inside a transaction callback gets a ctx from outside the callback`
	})
}

// PayChecked reports a ctx that ended once the callback returns.
func (a *Application) PayChecked(ctx context.Context, id string) error {
	order, err := a.orders.Get(ctx, id)
	if err != nil {
		return err
	}
	return a.tx.Within(ctx, func(ctx context.Context) error {
		defer func() {
			if ctx.Err() != nil {
				slog.WarnContext(ctx, "transaction ctx ended", "order_id", id)
			}
		}()
		return a.orders.Save(ctx, order) // allowed: the deferred func literal shares the callback's ctx
	})
}

// PayDeferred saves through a func literal the callback calls.
func (a *Application) PayDeferred(ctx context.Context, id string) error {
	order, err := a.orders.Get(ctx, id)
	if err != nil {
		return err
	}
	return a.tx.Within(ctx, func(ctx context.Context) error {
		save := func() error {
			return a.orders.Save(ctx, order) // allowed: the func literal captures the callback's ctx
		}
		return save()
	})
}

// PayTagged tags the callback's ctx with every label before the writes.
func (a *Application) PayTagged(ctx context.Context, id string, labels []string) error {
	order, err := a.orders.Get(ctx, id)
	if err != nil {
		return err
	}
	return a.tx.Within(ctx, func(ctx context.Context) error {
		for _, label := range labels {
			ctx = context.WithValue(ctx, traceKey{}, label)
		}
		if err := a.orders.Save(ctx, order); err != nil { // allowed: the loop derives ctx from the callback's ctx
			return err
		}
		return a.dispatcher.DispatchAll(ctx, order.Events.Drain()) // allowed
	})
}
