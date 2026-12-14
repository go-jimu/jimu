package application

import (
	"context"

	"github.com/go-jimu/components/transaction"
	"golang.org/x/sync/errgroup"

	"example.com/svc/internal/business/order/domain"
)

// Application runs order use cases.
type Application struct {
	tx     transaction.Transactor
	orders domain.Repository
}

// SaveSequential keeps the callback ctx sequential.
func (a *Application) SaveSequential(ctx context.Context, order *domain.Order) error {
	return a.tx.Within(ctx, func(txCtx context.Context) error { // allowed
		return a.orders.Save(txCtx, order)
	})
}

// SaveDetached passes a detached ctx into a goroutine.
func (a *Application) SaveDetached(ctx context.Context, order *domain.Order) error {
	return a.tx.Within(ctx, func(txCtx context.Context) error {
		detached := transaction.Detach(txCtx)
		go func(c context.Context) { // allowed: uses detached ctx
			_ = a.orders.Save(c, order)
		}(detached)
		return a.orders.Save(txCtx, order)
	})
}

// SaveConcurrent spawns a goroutine that captures the transaction ctx.
func (a *Application) SaveConcurrent(ctx context.Context, order *domain.Order) error {
	return a.tx.Within(ctx, func(txCtx context.Context) error {
		go func() { // want `go statement inside a transaction callback uses the transaction's ctx`
			_ = a.orders.Save(txCtx, order)
		}()
		return nil
	})
}

// SaveErrgroup runs errgroup.Group.Go capturing the transaction ctx.
func (a *Application) SaveErrgroup(ctx context.Context, order *domain.Order) error {
	return a.tx.Within(ctx, func(txCtx context.Context) error {
		var g errgroup.Group
		g.Go(func() error { // want `errgroup.Group.Go inside a transaction callback captures the transaction's ctx`
			return a.orders.Save(txCtx, order)
		})
		return g.Wait()
	})
}
