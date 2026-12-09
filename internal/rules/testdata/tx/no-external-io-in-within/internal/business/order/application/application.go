// Package application holds the order use cases.
package application

import (
	"context"
	"net/http"

	"github.com/go-jimu/components/event"
	"github.com/go-jimu/components/idempotency"
	"github.com/go-jimu/components/message"
	"github.com/go-jimu/components/message/inbox"
	"github.com/go-jimu/components/task"
	"github.com/go-jimu/components/transaction"

	"example.com/svc/gen/billing/private/v1/billingv1connect"
	"example.com/svc/internal/business/order/domain"
)

// Application runs the order use cases.
type Application struct {
	tx         transaction.Transactor
	orders     domain.Repository
	dispatcher event.Dispatcher
	publisher  message.Publisher
	enqueuer   task.Enqueuer
	billing    billingv1connect.BillingServiceClient
	client     *http.Client
	guard      *idempotency.Guard
	inbox      *inbox.Inbox
}

// Pay charges first, then commits the order and its events.
func (a *Application) Pay(ctx context.Context, id string) error {
	order, err := a.orders.Get(ctx, id)
	if err != nil {
		return err
	}
	if err := order.Pay(); err != nil {
		return err
	}
	if err := a.billing.Charge(ctx, id); err != nil { // allowed
		return err
	}
	return a.tx.Within(ctx, func(ctx context.Context) error {
		if err := a.orders.Save(ctx, order); err != nil {
			return err
		}
		return a.dispatcher.DispatchAll(ctx, order.Events.Drain())
	})
}

// PayAndPublish publishes from a helper inside the transaction.
func (a *Application) PayAndPublish(ctx context.Context, id string) error {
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
		return a.announce(ctx)
	})
}

func (a *Application) announce(ctx context.Context) error {
	return a.publisher.Publish(ctx, message.Message{}) // want `message.Publisher.Publish runs inside a transaction callback`
}

// Place enqueues and charges inside DoWithin.
func (a *Application) Place(ctx context.Context, id string) error {
	order, err := domain.NewOrder(id)
	if err != nil {
		return err
	}
	_, _, err = idempotency.DoWithin(ctx, a.guard, idempotency.Request{Scope: "order.place"}, func(ctx context.Context) (string, error) {
		if err := a.orders.Save(ctx, order); err != nil {
			return "", err
		}
		if err := a.enqueuer.Enqueue(ctx, task.Task{}); err != nil { // want `task.Enqueuer.Enqueue runs inside a transaction callback`
			return "", err
		}
		if err := a.billing.Charge(ctx, id); err != nil { // want `RPC client call billingv1connect.BillingServiceClient.Charge runs inside`
			return "", err
		}
		return order.ID, a.dispatcher.DispatchAll(ctx, order.Events.Drain())
	})
	return err
}

// Receive calls HTTP inside a joined inbox callback.
func (a *Application) Receive(ctx context.Context, messageID string) error {
	order, err := domain.NewOrder(messageID)
	if err != nil {
		return err
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, "http://example.com", nil)
	if err != nil {
		return err
	}
	return a.tx.Within(ctx, func(ctx context.Context) error {
		_, err := a.inbox.JoinTx(ctx, "order.receive", messageID, func(ctx context.Context) error {
			if err := a.orders.Save(ctx, order); err != nil {
				return err
			}
			if _, err := a.client.Do(request); err != nil { // want `net/http Client.Do runs inside a transaction callback`
				return err
			}
			return a.dispatcher.DispatchAll(ctx, order.Events.Drain())
		})
		return err
	})
}
