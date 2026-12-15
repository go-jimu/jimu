package application

import (
	"context"

	"github.com/go-jimu/components/transaction"

	"example.com/svc/internal/business/order/application/ledger"
	"example.com/svc/internal/business/order/domain"
)

// NestedAcrossPackages reaches a second Within through a helper of another package.
func (a *Application) NestedAcrossPackages(ctx context.Context, order *domain.Order) error {
	return a.tx.Within(ctx, func(ctx context.Context) error {
		return ledger.Record(ctx, a.tx, a.orders, order) // want `ledger.Record opens a transaction inside another transaction callback`
	})
}

// DetachedAcrossPackages runs helpers of another package that commit on their own.
func (a *Application) DetachedAcrossPackages(ctx context.Context, order *domain.Order) error {
	return a.tx.Within(ctx, func(ctx context.Context) error {
		if err := ledger.Record(transaction.Detach(ctx), a.tx, a.orders, order); err != nil { // allowed: detached at the call
			return err
		}
		return ledger.RecordDetached(ctx, a.tx, a.orders, order) // allowed: the helper detaches
	})
}

// DetachedInPackage runs a helper of this package that detaches before it opens its transaction.
func (a *Application) DetachedInPackage(ctx context.Context, order *domain.Order) error {
	return a.tx.Within(ctx, func(ctx context.Context) error {
		return a.recordDetached(ctx, order) // allowed: the helper detaches
	})
}

func (a *Application) recordDetached(ctx context.Context, order *domain.Order) error {
	return a.record(transaction.Detach(ctx), order)
}

func (a *Application) record(ctx context.Context, order *domain.Order) error {
	return a.tx.Within(ctx, func(ctx context.Context) error {
		return a.orders.Save(ctx, order)
	})
}
