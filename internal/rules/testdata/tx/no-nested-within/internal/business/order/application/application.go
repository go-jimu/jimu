// Package application holds the order use cases.
package application

import (
	"context"
	"errors"

	"github.com/go-jimu/components/event"
	"github.com/go-jimu/components/message/inbox"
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

// RetryConflict retries a rolled-back transaction on conflict and returns once it commits.
func (a *Application) RetryConflict(ctx context.Context, id string) error {
	errConflict := errors.New("conflict")
	for range 3 {
		order, err := a.orders.Get(ctx, id)
		if err != nil {
			return err
		}
		err = a.tx.Within(ctx, func(ctx context.Context) error { // allowed: returns once committed, looping only on conflict
			return a.orders.Save(ctx, order)
		})
		if !errors.Is(err, errConflict) {
			return err
		}
	}
	return errConflict
}

// RetryCombined retries on either of two transient errors combined with ||.
func (a *Application) RetryCombined(ctx context.Context, id string) error {
	errA := errors.New("a")
	errB := errors.New("b")
	for attempt := range 3 {
		order, err := a.orders.Get(ctx, id)
		if err != nil {
			return err
		}
		err = a.tx.Within(ctx, func(ctx context.Context) error { // allowed: returns once committed, looping only on errA or errB
			return a.orders.Save(ctx, order)
		})
		retryable := errors.Is(err, errA) || errors.Is(err, errB)
		if !retryable || attempt == 2 {
			return err
		}
	}
	return errA
}

// RetryViaHelper retries a transaction wrapped inside a same-package helper.
func (a *Application) RetryViaHelper(ctx context.Context, id string) error {
	errConflict := errors.New("conflict")
	for attempt := range 3 {
		err := a.saveOnce(ctx, id)
		if !errors.Is(err, errConflict) || attempt == 2 {
			return err
		}
	}
	return errConflict
}

func (a *Application) saveOnce(ctx context.Context, id string) error {
	order, err := a.orders.Get(ctx, id)
	if err != nil {
		return err
	}
	return a.tx.Within(ctx, func(ctx context.Context) error { // allowed: retried via caller helper loop on conflict only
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
	for attempt := range 3 {
		err := a.saveSecond(ctx, id)
		if !errors.Is(err, errConflict) || attempt == 2 {
			return err
		}
	}
	return errConflict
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
