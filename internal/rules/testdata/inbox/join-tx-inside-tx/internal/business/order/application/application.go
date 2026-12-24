package application

import (
	"context"

	"github.com/go-jimu/components/message/inbox"
	"github.com/go-jimu/components/transaction"

	"example.com/svc/internal/business/order/domain"
)

// Application runs order use cases.
type Application struct {
	tx     transaction.Transactor
	inbox  *inbox.Inbox
	orders domain.Repository
}

// HandleInCallback runs the write inside JoinTx's callback.
func (a *Application) HandleInCallback(ctx context.Context, messageID string, order *domain.Order) error {
	return a.tx.Within(ctx, func(ctx context.Context) error {
		_, err := a.inbox.JoinTx(ctx, "order.handle", messageID, func(ctx context.Context) error { // allowed
			return a.orders.Save(ctx, order)
		})
		return err
	})
}

// HandleGuarded checks duplicate before writing after JoinTx.
func (a *Application) HandleGuarded(ctx context.Context, messageID string, order *domain.Order) error {
	return a.tx.Within(ctx, func(ctx context.Context) error {
		dup, err := a.inbox.JoinTx(ctx, "order.handle", messageID, func(context.Context) error { return nil })
		if err != nil || dup {
			return err
		}
		return a.orders.Save(ctx, order) // allowed: guarded by dup check
	})
}

// HandleOutsideTx calls JoinTx without an enclosing transaction.
func (a *Application) HandleOutsideTx(ctx context.Context, messageID string, order *domain.Order) error {
	_, err := a.inbox.JoinTx(ctx, "order.handle", messageID, func(ctx context.Context) error { // want `inbox.Inbox.JoinTx runs outside a transaction callback`
		return a.orders.Save(ctx, order)
	})
	return err
}

// HandleUnguarded ignores duplicate and writes after JoinTx.
func (a *Application) HandleUnguarded(ctx context.Context, messageID string, order *domain.Order) error {
	return a.tx.Within(ctx, func(ctx context.Context) error {
		_, err := a.inbox.JoinTx(ctx, "order.handle", messageID, func(context.Context) error { return nil })
		if err != nil {
			return err
		}
		return a.orders.Save(ctx, order) // want `domain.Repository.Save runs after inbox.JoinTx without checking its duplicate result`
	})
}

// RemoveUnguarded ignores duplicate and removes the order after JoinTx.
func (a *Application) RemoveUnguarded(ctx context.Context, messageID, id string) error {
	return a.tx.Within(ctx, func(ctx context.Context) error {
		if _, err := a.inbox.JoinTx(ctx, "order.remove", messageID, func(context.Context) error { return nil }); err != nil {
			return err
		}
		return a.orders.Remove(ctx, id) // want `domain.Repository.Remove runs after inbox.JoinTx without checking its duplicate result`
	})
}

// Once forwards a caller's callback to inbox.JoinTx so callers run it inside their own Within.
func Once(ctx context.Context, ib *inbox.Inbox, consumer, messageID string, fn func(context.Context) error) (bool, error) {
	dup, err := ib.JoinTx(ctx, consumer, messageID, fn) // allowed: forwarding combinator
	return !dup, err
}
