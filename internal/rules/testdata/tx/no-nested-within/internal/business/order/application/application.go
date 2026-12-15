// Package application holds the order use cases.
package application

import (
	"context"
	"errors"

	"github.com/go-jimu/components/event"
	"github.com/go-jimu/components/message/inbox"
	"github.com/go-jimu/components/retry"
	"github.com/go-jimu/components/transaction"

	"example.com/svc/internal/business/order/domain"
)

// Application runs the order use cases.
type Application struct {
	tx         transaction.Transactor
	orders     domain.Repository
	invoices   domain.InvoiceRepository
	dispatcher event.Dispatcher
	inbox      *inbox.Inbox
}

// Pay commits the paid order and its events in one transaction.
func (a *Application) Pay(ctx context.Context, id string) error {
	order, err := a.orders.Get(ctx, id)
	if err != nil {
		return err
	}
	if err := order.Pay(); err != nil {
		return err
	}
	return a.tx.Within(ctx, func(ctx context.Context) error { // allowed
		if err := a.orders.Save(ctx, order); err != nil {
			return err
		}
		return a.dispatcher.DispatchAll(ctx, order.Events.Drain())
	})
}

// Receive joins the inbox to the use case's transaction.
func (a *Application) Receive(ctx context.Context, messageID string) error {
	order, err := domain.NewOrder(messageID)
	if err != nil {
		return err
	}
	return a.tx.Within(ctx, func(ctx context.Context) error {
		_, err := a.inbox.JoinTx(ctx, "order.receive", messageID, func(ctx context.Context) error { // allowed
			if err := a.orders.Save(ctx, order); err != nil {
				return err
			}
			return a.dispatcher.DispatchAll(ctx, order.Events.Drain())
		})
		return err
	})
}

// Nested reaches a second Within through a helper.
func (a *Application) Nested(ctx context.Context, id string) error {
	order, err := domain.NewOrder(id)
	if err != nil {
		return err
	}
	return a.tx.Within(ctx, func(ctx context.Context) error {
		return a.saveInOwnTransaction(ctx, order)
	})
}

func (a *Application) saveInOwnTransaction(ctx context.Context, order *domain.Order) error {
	return a.tx.Within(ctx, func(ctx context.Context) error { // want `transaction.Transactor.Within opens a transaction inside another transaction callback`
		return a.orders.Save(ctx, order)
	})
}

// Detached commits the invoice on its own under a detached ctx.
func (a *Application) Detached(ctx context.Context, id string) error {
	order, err := domain.NewOrder(id)
	if err != nil {
		return err
	}
	invoice := domain.NewInvoice(id)
	return a.tx.Within(ctx, func(ctx context.Context) error {
		if err := a.orders.Save(ctx, order); err != nil {
			return err
		}
		return a.tx.Within(transaction.Detach(ctx), func(ctx context.Context) error { // allowed
			return a.invoices.Save(ctx, invoice)
		})
	})
}

// Twice opens two transactions one after the other.
func (a *Application) Twice(ctx context.Context, id string) error {
	order, err := domain.NewOrder(id)
	if err != nil {
		return err
	}
	if err := a.tx.Within(ctx, func(ctx context.Context) error { return a.orders.Save(ctx, order) }); err != nil {
		return err
	}
	return a.tx.Within(ctx, func(ctx context.Context) error { // want `opens a second transaction in Twice`
		return a.dispatcher.DispatchAll(ctx, order.Events.Drain())
	})
}

// Either opens one of two transactions.
func (a *Application) Either(ctx context.Context, id string, express bool) error {
	order, err := domain.NewOrder(id)
	if err != nil {
		return err
	}
	if express {
		return a.tx.Within(ctx, func(ctx context.Context) error { // allowed
			if err := a.orders.Save(ctx, order); err != nil {
				return err
			}
			return a.dispatcher.DispatchAll(ctx, order.Events.Drain())
		})
	}
	return a.tx.Within(ctx, func(ctx context.Context) error { // allowed
		if err := a.orders.Save(ctx, order); err != nil {
			return err
		}
		return a.dispatcher.DispatchAll(ctx, order.Events.Drain())
	})
}

// Batch opens a transaction on every turn of a loop.
func (a *Application) Batch(ctx context.Context, ids []string) error {
	for _, id := range ids {
		order, err := domain.NewOrder(id)
		if err != nil {
			return err
		}
		if err := a.tx.Within(ctx, func(ctx context.Context) error { return a.orders.Save(ctx, order) }); err != nil { // want `opens a transaction in a loop in Batch`
			return err
		}
	}
	return nil
}

// RetryConflict retries a rolled-back transaction on conflict through retry.Do.
func (a *Application) RetryConflict(ctx context.Context, id string) error {
	errConflict := errors.New("conflict")
	return retry.Do(ctx, func(ctx context.Context) error {
		order, err := a.orders.Get(ctx, id)
		if err != nil {
			return err
		}
		return a.tx.Within(ctx, func(ctx context.Context) error { // allowed: retry.Do runs the attempt again
			return a.orders.Save(ctx, order)
		})
	}, retry.WithErrors(errConflict))
}

// RetryViaHelper retries a transaction a same-package helper opens.
func (a *Application) RetryViaHelper(ctx context.Context, id string) error {
	errConflict := errors.New("conflict")
	return retry.Do(ctx, func(ctx context.Context) error {
		return a.saveOnce(ctx, id)
	}, retry.WithErrors(errConflict))
}

func (a *Application) saveOnce(ctx context.Context, id string) error {
	order, err := a.orders.Get(ctx, id)
	if err != nil {
		return err
	}
	return a.tx.Within(ctx, func(ctx context.Context) error { // allowed: one transaction for each attempt
		return a.orders.Save(ctx, order)
	})
}

// LoopConflict retries with a loop of its own.
func (a *Application) LoopConflict(ctx context.Context, id string) error {
	errConflict := errors.New("conflict")
	for range 3 {
		order, err := a.orders.Get(ctx, id)
		if err != nil {
			return err
		}
		err = a.tx.Within(ctx, func(ctx context.Context) error { // want `opens a transaction in a loop in LoopConflict`
			return a.orders.Save(ctx, order)
		})
		if !errors.Is(err, errConflict) {
			return err
		}
	}
	return errConflict
}

// LoopViaHelper loops over a same-package helper that opens a transaction.
func (a *Application) LoopViaHelper(ctx context.Context, ids []string) error {
	for _, id := range ids {
		if err := a.saveLooped(ctx, id); err != nil {
			return err
		}
	}
	return nil
}

func (a *Application) saveLooped(ctx context.Context, id string) error {
	order, err := a.orders.Get(ctx, id)
	if err != nil {
		return err
	}
	return a.tx.Within(ctx, func(ctx context.Context) error { // want `opens a transaction in a loop in LoopViaHelper`
		return a.orders.Save(ctx, order)
	})
}

// TwoPhaseWithRetry opens one transaction and then runs a second transaction through a retry helper.
func (a *Application) TwoPhaseWithRetry(ctx context.Context, id string) error {
	order, err := domain.NewOrder(id)
	if err != nil {
		return err
	}
	if err := a.tx.Within(ctx, func(ctx context.Context) error { return a.orders.Save(ctx, order) }); err != nil {
		return err
	}
	return a.retrySecond(ctx, id)
}

func (a *Application) retrySecond(ctx context.Context, id string) error {
	errConflict := errors.New("conflict")
	return retry.Do(ctx, func(ctx context.Context) error {
		return a.saveSecond(ctx, id)
	}, retry.WithErrors(errConflict))
}

func (a *Application) saveSecond(ctx context.Context, id string) error {
	order, err := a.orders.Get(ctx, id)
	if err != nil {
		return err
	}
	return a.tx.Within(ctx, func(ctx context.Context) error { // want `opens a second transaction in TwoPhaseWithRetry`
		return a.orders.Save(ctx, order)
	})
}
