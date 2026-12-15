// Package persistence holds helpers that commit an order.
package persistence

import (
	"context"

	"github.com/go-jimu/components/transaction"

	"example.com/svc/internal/business/order/domain"
)

// SaveInOwnTx saves an order in a transaction it opens.
func SaveInOwnTx(ctx context.Context, tx transaction.Transactor, orders domain.Repository, order *domain.Order) error {
	return tx.Within(ctx, func(ctx context.Context) error {
		return orders.Save(ctx, order)
	})
}
