// Package application holds the order use cases.
package application

import (
	"context"

	"github.com/go-jimu/components/event"
	"github.com/go-jimu/components/idempotency"
	"github.com/go-jimu/components/message/inbox"
	"github.com/go-jimu/components/task"
	"github.com/go-jimu/components/transaction"

	"example.com/svc/internal/business/order/domain"
)

// NotificationPort is the Application Port to the notification service.
type NotificationPort interface {
	NotifyCancelled(ctx context.Context, orderID string) error
}

// Application runs the order use cases.
type Application struct {
	tx         transaction.Transactor
	orders     domain.Repository
	payment    domain.Payment
	discount   domain.DiscountPolicy
	notifier   NotificationPort
	dispatcher event.Dispatcher
	enqueuer   task.Enqueuer
	guard      *idempotency.Guard
	inbox      *inbox.Inbox
	archive    domain.ArchiveRepository
	minimum    domain.AmountRule
}

// Pay charges before the transaction, then commits the order and its events.
func (a *Application) Pay(ctx context.Context, id string) error {
	order, err := a.orders.Get(ctx, id)
	if err != nil {
		return err
	}
	chargeID, err := a.payment.Charge(ctx, id, order.Total-a.discount.Discount(order)) // allowed: the Port runs before Within
	if err != nil {
		return err
	}
	if err := order.Pay(chargeID); err != nil {
		return err
	}
	return a.tx.Within(ctx, func(ctx context.Context) error {
		if err := a.orders.Save(ctx, order); err != nil {
			return err
		}
		return a.dispatcher.DispatchAll(ctx, order.Events.Drain())
	})
}

// PayInside charges inside the transaction.
func (a *Application) PayInside(ctx context.Context, id string) error {
	order, err := a.orders.Get(ctx, id)
	if err != nil {
		return err
	}
	return a.tx.Within(ctx, func(ctx context.Context) error {
		chargeID, err := a.charge(ctx, order)
		if err != nil {
			return err
		}
		if err := order.Pay(chargeID); err != nil {
			return err
		}
		if err := a.orders.Save(ctx, order); err != nil {
			return err
		}
		return a.dispatcher.DispatchAll(ctx, order.Events.Drain())
	})
}

func (a *Application) charge(ctx context.Context, order *domain.Order) (string, error) {
	amount := order.Total - a.discount.Discount(order) // allowed: the domain implements DiscountPolicy
	return a.payment.Charge(ctx, order.ID, amount)     // want `the Port call domain.Payment.Charge runs inside a transaction callback`
}

// Cancel cancels an order once per request: after the replay gate it loads, cancels and saves.
func (a *Application) Cancel(ctx context.Context, requestID, id string) error {
	_, _, err := idempotency.DoWithin(ctx, a.guard, idempotency.Request{Scope: "order.cancel", Key: requestID}, func(ctx context.Context) (string, error) {
		order, err := a.orders.Get(ctx, id) // allowed: the load follows the gate
		if err != nil {
			return "", err
		}
		if err := order.Cancel(); err != nil { // allowed
			return "", err
		}
		if err := a.orders.Save(ctx, order); err != nil { // allowed
			return "", err
		}
		return order.ID, a.dispatcher.DispatchAll(ctx, order.Events.Drain()) // allowed
	})
	return err
}

// CancelAndNotify notifies and enqueues a follow-up inside a joined inbox callback.
func (a *Application) CancelAndNotify(ctx context.Context, messageID, id string) error {
	return a.tx.Within(ctx, func(ctx context.Context) error {
		_, err := a.inbox.JoinTx(ctx, "order.cancel", messageID, func(ctx context.Context) error {
			order, err := a.orders.Get(ctx, id)
			if err != nil {
				return err
			}
			if err := order.Cancel(); err != nil {
				return err
			}
			if err := a.orders.Save(ctx, order); err != nil {
				return err
			}
			if err := a.notifier.NotifyCancelled(ctx, id); err != nil { // want `the Port call application.NotificationPort.NotifyCancelled runs inside`
				return err
			}
			if err := a.enqueuer.Enqueue(ctx, task.Task{}); err != nil { // want `task.Enqueuer.Enqueue runs inside a transaction callback`
				return err
			}
			return a.dispatcher.DispatchAll(ctx, order.Events.Drain())
		})
		return err
	})
}

// Archive checks the order's total and archives it in one transaction.
func (a *Application) Archive(ctx context.Context, id string) error {
	order, err := a.orders.Get(ctx, id)
	if err != nil {
		return err
	}
	return a.tx.Within(ctx, func(ctx context.Context) error {
		if !a.minimum.Allow(order.Total) { // allowed: the domain implements AmountRule with Minimum
			return nil
		}
		return a.archive.Save(ctx, order) // allowed: ArchiveRepository is a Repository whose Save comes from Saver
	})
}

// Received records a received message in the caller's transaction, as inbox.Inbox.JoinTx does.
type Received interface {
	JoinTx(ctx context.Context, consumer, messageID string, fn func(context.Context) error) (duplicate bool, err error)
}

// Apply saves an order once per received message.
func (a *Application) Apply(ctx context.Context, received Received, order *domain.Order, messageID string) error {
	return a.tx.Within(ctx, func(ctx context.Context) error {
		_, err := received.JoinTx(ctx, "order", messageID, func(ctx context.Context) error { // allowed: an interface restating inbox.Inbox.JoinTx joins the transaction
			if err := a.notifier.NotifyCancelled(ctx, order.ID); err != nil { // want `the Port call application.NotificationPort.NotifyCancelled runs inside a transaction callback`
				return err
			}
			return a.orders.Save(ctx, order)
		})
		return err
	})
}

// Store adds a lease to the order Repository.
type Store interface {
	domain.Repository
	Lease(ctx context.Context, orderID string) error
}

// Keep saves through an interface that embeds the Repository.
func (a *Application) Keep(ctx context.Context, store Store, order *domain.Order) error {
	return a.tx.Within(ctx, func(ctx context.Context) error {
		if err := store.Lease(ctx, order.ID); err != nil { // want `the Port call application.Store.Lease runs inside a transaction callback`
			return err
		}
		return store.Save(ctx, order) // allowed: Save is the Repository's method, promoted through the embedding
	})
}

// UnitOfWork restates the Transactor.
type UnitOfWork interface {
	Within(ctx context.Context, fn func(ctx context.Context) error) error
}

// Settle notifies inside a transaction opened through a restated Transactor.
func (a *Application) Settle(ctx context.Context, work UnitOfWork, order *domain.Order) error {
	return work.Within(ctx, func(ctx context.Context) error {
		if err := a.notifier.NotifyCancelled(ctx, order.ID); err != nil { // want `the Port call application.NotificationPort.NotifyCancelled runs inside a transaction callback`
			return err
		}
		return a.orders.Save(ctx, order)
	})
}

// Transactions restates the Transactor and the Dispatcher as one Port.
type Transactions interface {
	Within(ctx context.Context, fn func(context.Context) error) error
	Dispatch(ctx context.Context, e domain.Event) error
	DispatchAll(ctx context.Context, events []domain.Event) error
	Announce(ctx context.Context, events ...domain.Event) error
}

// Close dispatches through an interface restating the Dispatcher.
func (a *Application) Close(ctx context.Context, work Transactions, order *domain.Order) error {
	return work.Within(ctx, func(ctx context.Context) error {
		if err := a.orders.Save(ctx, order); err != nil {
			return err
		}
		if err := work.Dispatch(ctx, domain.OrderCancelled{OrderID: order.ID}); err != nil { // allowed: the method restates event.Dispatcher.Dispatch
			return err
		}
		if err := work.Announce(ctx, order.Events.Drain()...); err != nil { // want `the Port call application.Transactions.Announce runs inside a transaction callback`
			return err
		}
		return work.DispatchAll(ctx, order.Events.Drain()) // allowed: the method restates event.Dispatcher.DispatchAll
	})
}
