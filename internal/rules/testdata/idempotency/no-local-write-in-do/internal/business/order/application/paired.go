package application

import (
	"context"

	"github.com/go-jimu/components/idempotency"
	"github.com/go-jimu/components/transaction"

	"example.com/svc/internal/business/order/application/persistence"
	"example.com/svc/internal/business/order/domain"
)

// Committing runs order use cases that open a transaction of their own.
type Committing struct {
	guard  *idempotency.Guard
	tx     transaction.Transactor
	orders domain.Repository
}

// CreateInOwnTx saves in a transaction this package opens inside idempotency.Do.
func (a *Committing) CreateInOwnTx(ctx context.Context, order *domain.Order) error {
	_, _, err := idempotency.Do(ctx, a.guard, idempotency.Request{Scope: "order.create-own-tx", Key: order.ID}, func(ctx context.Context) (string, error) {
		return order.ID, a.tx.Within(ctx, func(ctx context.Context) error {
			return a.orders.Save(ctx, order) // want `domain.Repository.Save runs inside an idempotency.Do callback`
		})
	})
	return err
}

// CreateInOwnTxAcrossPackages saves in a transaction another package opens inside idempotency.Do.
func (a *Committing) CreateInOwnTxAcrossPackages(ctx context.Context, order *domain.Order) error {
	_, _, err := idempotency.Do(ctx, a.guard, idempotency.Request{Scope: "order.create-own-tx-across", Key: order.ID}, func(ctx context.Context) (string, error) {
		return order.ID, persistence.SaveInOwnTx(ctx, a.tx, a.orders, order) // want `persistence.SaveInOwnTx writes an aggregate inside an idempotency.Do callback`
	})
	return err
}
