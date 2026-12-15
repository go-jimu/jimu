// Package application holds the order use cases.
package application

import (
	"context"
	"errors"
	"slices"

	"github.com/go-jimu/components/retry"
	"github.com/go-jimu/components/task"
	"github.com/go-jimu/components/transaction"

	"example.com/svc/internal/business/order/application/ledger"
	"example.com/svc/internal/business/order/domain"
	"example.com/svc/internal/pkg/workerpool"
)

var (
	errConflict = errors.New("conflict")
	errNotHeld  = errors.New("not held")
)

// Application runs the order use cases.
type Application struct {
	tx       transaction.Transactor
	orders   domain.Repository
	enqueuer task.Enqueuer
}

// Close commits one order in one transaction.
func (a *Application) Close(ctx context.Context, id string) error {
	return a.saveOnce(ctx, id)
}

func (a *Application) saveOnce(ctx context.Context, id string) error {
	order, err := a.orders.Get(ctx, id)
	if err != nil {
		return err
	}
	return a.tx.Within(ctx, func(ctx context.Context) error { // allowed: one transaction for each call and each attempt
		return a.orders.Save(ctx, order)
	})
}

// CloseEach enqueues one task for each order, and the task handler calls Close for one.
func (a *Application) CloseEach(ctx context.Context, tasks []task.Task) error {
	for _, t := range tasks {
		if err := a.enqueuer.Enqueue(ctx, t); err != nil { // allowed: each task commits in a use case of its own
			return err
		}
	}
	return nil
}

// PoolEach hands a worker pool one func literal for each order, which commits once for each turn as a loop of its own does.
func (a *Application) PoolEach(ctx context.Context, ids []string) error {
	pool := &workerpool.Pool{}
	for _, id := range ids {
		pool.Go(func(ctx context.Context) error {
			return a.saveOnce(ctx, id) // want `Application.saveOnce opens a transaction in a loop in PoolEach`
		})
	}
	return pool.Wait(ctx)
}

// PoolOnce hands a worker pool one transaction.
func (a *Application) PoolOnce(ctx context.Context, id string) error {
	pool := &workerpool.Pool{}
	pool.Go(func(ctx context.Context) error {
		return a.saveOnce(ctx, id) // allowed: handed once
	})
	return pool.Wait(ctx)
}

// RangeEach opens a transaction for each item of an iterator function.
func (a *Application) RangeEach(ctx context.Context, ids []string) error {
	for id := range slices.Values(ids) {
		order, err := domain.NewOrder(id)
		if err != nil {
			return err
		}
		if err := a.tx.Within(ctx, func(ctx context.Context) error { return a.orders.Save(ctx, order) }); err != nil { // want `opens a transaction in a loop in RangeEach`
			return err
		}
	}
	return nil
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

// RetryConflict retries a rolled-back transaction on conflict through retry.Do.
func (a *Application) RetryConflict(ctx context.Context, id string) error {
	return retry.Do(ctx, func(ctx context.Context) error {
		order, err := a.orders.Get(ctx, id)
		if err != nil {
			return err
		}
		return a.tx.Within(ctx, func(ctx context.Context) error { // allowed: retry.Do runs the attempt again
			return a.orders.Save(ctx, order)
		})
	}, retry.WithErrors(errConflict))
}

// RetryViaHelper retries a transaction a same-package helper opens, on a conflict and on a state another flow has yet to reach.
func (a *Application) RetryViaHelper(ctx context.Context, id string) error {
	return retry.Do(ctx, func(ctx context.Context) error {
		return a.saveOnce(ctx, id)
	}, retry.WithErrors(errConflict, errNotHeld))
}

// RetryAcrossPackages retries a transaction a function of another package opens.
func (a *Application) RetryAcrossPackages(ctx context.Context, order *domain.Order) error {
	return retry.Do(ctx, func(ctx context.Context) error {
		return ledger.Record(ctx, a.tx, a.orders, order) // allowed: retry.Do runs the attempt again
	}, retry.WithErrors(errConflict))
}

// LoopConflict retries with a loop of its own.
func (a *Application) LoopConflict(ctx context.Context, id string) error {
	for range 3 {
		order, err := a.orders.Get(ctx, id)
		if err != nil {
			return err
		}
		err = a.tx.Within(ctx, func(ctx context.Context) error { // want `opens a transaction in a loop in LoopConflict`
			return a.orders.Save(ctx, order)
		})
		if !errors.Is(err, errConflict) {
			return err
		}
	}
	return errConflict
}

// LoopViaHelper loops over a same-package helper that opens a transaction.
func (a *Application) LoopViaHelper(ctx context.Context, ids []string) error {
	for _, id := range ids {
		if err := a.saveLooped(ctx, id); err != nil { // want `Application.saveLooped opens a transaction in a loop in LoopViaHelper`
			return err
		}
	}
	return nil
}

// LoopViaSameHelper loops over the helper another use case loops over, and is reported for itself.
func (a *Application) LoopViaSameHelper(ctx context.Context, ids []string) error {
	for _, id := range ids {
		if err := a.saveLooped(ctx, id); err != nil { // want `Application.saveLooped opens a transaction in a loop in LoopViaSameHelper`
			return err
		}
	}
	return nil
}

// ViaLoopingHelper calls once a helper that holds the loop, which is reported where the loop is.
func (a *Application) ViaLoopingHelper(ctx context.Context, ids []string) error {
	return a.saveEach(ctx, ids) // allowed: the loop is saveEach's
}

func (a *Application) saveEach(ctx context.Context, ids []string) error {
	for _, id := range ids {
		if err := a.saveLooped(ctx, id); err != nil { // want `Application.saveLooped opens a transaction in a loop in saveEach`
			return err
		}
	}
	return nil
}

// LoopInAttempt loops inside a func literal, and is named for the function that holds it.
func (a *Application) LoopInAttempt(ctx context.Context, ids []string) error {
	return retry.Do(ctx, func(ctx context.Context) error {
		for _, id := range ids {
			if err := a.saveLooped(ctx, id); err != nil { // want `opens a transaction in a loop in LoopInAttempt`
				return err
			}
		}
		return nil
	}, retry.WithErrors(errConflict))
}

func (a *Application) saveLooped(ctx context.Context, id string) error {
	order, err := a.orders.Get(ctx, id)
	if err != nil {
		return err
	}
	return a.tx.Within(ctx, func(ctx context.Context) error { // allowed: each loop over saveLooped is reported at its call
		return a.orders.Save(ctx, order)
	})
}

// LoopTwoErrors retries on a conflict and on a state another flow has yet to reach, with a loop of its own.
func (a *Application) LoopTwoErrors(ctx context.Context, id string) error {
	var err error
	for attempt := range 3 {
		if attempt > 0 && errors.Is(err, errNotHeld) {
			if ctx.Err() != nil {
				return errors.Join(err, ctx.Err())
			}
		}
		err = a.tx.Within(ctx, func(ctx context.Context) error { // want `opens a transaction in a loop in LoopTwoErrors`
			return a.orders.Save(ctx, nil)
		})
		if !errors.Is(err, errConflict) && !errors.Is(err, errNotHeld) {
			return err
		}
	}
	return err
}

// LoopAcrossPackages loops over a function of another package that opens a transaction.
func (a *Application) LoopAcrossPackages(ctx context.Context, orders []*domain.Order) error {
	for _, order := range orders {
		if err := ledger.Record(ctx, a.tx, a.orders, order); err != nil { // want `ledger.Record opens a transaction in a loop in LoopAcrossPackages`
			return err
		}
	}
	return nil
}

// Twice opens one transaction after another, which tx/no-nested-within reports.
func (a *Application) Twice(ctx context.Context, order *domain.Order) error {
	if err := a.tx.Within(ctx, func(ctx context.Context) error { return a.orders.Save(ctx, order) }); err != nil {
		return err
	}
	return a.tx.Within(ctx, func(ctx context.Context) error { return a.orders.Save(ctx, order) })
}
