// Package ledger holds helpers that commit on their own.
package ledger

import (
	"context"

	"github.com/go-jimu/components/transaction"

	"example.com/svc/internal/business/order/domain"
)

// Record saves an order in a transaction it opens on ctx.
func Record(ctx context.Context, tx transaction.Transactor, orders domain.Repository, order *domain.Order) error {
	return tx.Within(ctx, func(ctx context.Context) error {
		return orders.Save(ctx, order)
	})
}

// RecordDetached saves an order in a transaction of its own, apart from the one ctx carries.
func RecordDetached(ctx context.Context, tx transaction.Transactor, orders domain.Repository, order *domain.Order) error {
	return Record(transaction.Detach(ctx), tx, orders, order)
}
