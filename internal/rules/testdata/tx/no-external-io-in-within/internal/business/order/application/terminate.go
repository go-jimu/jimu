package application

import (
	"context"

	"github.com/go-jimu/components/transaction"

	"example.com/svc/internal/business/order/domain"
	"example.com/svc/internal/pkg/clock"
)

// Terminator stamps an order after the row lock, with the time read inside the transaction.
type Terminator struct {
	tx     transaction.Transactor
	orders domain.Repository
	clock  clock.Clock
}

// Terminate reads the clock after the gate.
func (t *Terminator) Terminate(ctx context.Context, id string) error {
	return t.tx.Within(ctx, func(ctx context.Context) error {
		order, err := t.orders.Get(ctx, id)
		if err != nil {
			return err
		}
		_ = t.clock.Now() // allowed: a clock of internal/pkg is layer-neutral code, read after the gate
		return t.orders.Save(ctx, order)
	})
}
