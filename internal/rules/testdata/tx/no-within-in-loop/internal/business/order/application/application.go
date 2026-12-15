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
	due      DueOrders
}

// DueOrders lists the orders past their deadline and not yet closed.
type DueOrders interface {
	ListDue(ctx context.Context, limit int) ([]string, error)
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

// CloseDue closes the orders the query lists as due, and closing one takes it out of the list.
func (a *Application) CloseDue(ctx context.Context, limit int) error {
	ids, err := a.due.ListDue(ctx, limit)
	if err != nil {
		return err
	}
	var failed []error
	for _, id := range ids {
		if err := a.saveOnce(ctx, id); err != nil { // allowed: the query is the record of the orders left
			failed = append(failed, err)
		}
	}
	return errors.Join(failed...)
}

// CloseDuePages lists and closes a page at a time until the query lists none.
func (a *Application) CloseDuePages(ctx context.Context) error {
	for {
		ids, err := a.due.ListDue(ctx, 10)
		if err != nil || len(ids) == 0 {
			return err
		}
		for _, id := range ids {
			if err := a.tx.Within(ctx, func(ctx context.Context) error { return a.orders.Save(ctx, nil) }); err != nil { // allowed: the innermost loop ranges over what the query listed
				return errors.Join(errNotHeld, err, errors.New(id))
			}
		}
	}
}

// CloseDuePooled hands a worker pool one func literal for each order the query lists.
func (a *Application) CloseDuePooled(ctx context.Context, limit int) error {
	ids, err := a.due.ListDue(ctx, limit)
	if err != nil {
		return err
	}
	pool := &workerpool.Pool{}
	for _, id := range ids {
		pool.Go(func(ctx context.Context) error {
			return a.saveOnce(ctx, id) // allowed: the loop ranges over what the query listed
		})
	}
	return pool.Wait(ctx)
}

// CloseListed closes the ids it was handed, which no persisted state lists.
func (a *Application) CloseListed(ctx context.Context, ids []string) error {
	for _, id := range ids {
		if err := a.saveOnce(ctx, id); err != nil { // want `Application.saveOnce opens a transaction in a loop in CloseListed`
			return err
		}
	}
	return nil
}

// CloseMerged closes the listed orders and the ones it was handed.
func (a *Application) CloseMerged(ctx context.Context, more []string) error {
	ids, err := a.due.ListDue(ctx, 10)
	if err != nil {
		return err
	}
	ids = append(ids, more...)
	for _, id := range ids {
		if err := a.saveOnce(ctx, id); err != nil { // want `Application.saveOnce opens a transaction in a loop in CloseMerged`
			return err
		}
	}
	return nil
}

// CloseSorted closes what a call without the ctx returned, which reads no persisted state.
func (a *Application) CloseSorted(ctx context.Context, ids []string) error {
	for _, id := range slices.Sorted(slices.Values(ids)) {
		if err := a.saveOnce(ctx, id); err != nil { // want `Application.saveOnce opens a transaction in a loop in CloseSorted`
			return err
		}
	}
	return nil
}

// CloseDueViaHelper hands the listed orders to a helper that holds the loop, which is reported as that helper's loop.
func (a *Application) CloseDueViaHelper(ctx context.Context) error {
	ids, err := a.due.ListDue(ctx, 10)
	if err != nil {
		return err
	}
	return runEach(ctx, ids, func(ctx context.Context, id string) error {
		return a.saveOnce(ctx, id) // want `Application.saveOnce opens a transaction in a loop in CloseDueViaHelper`
	})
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

// EachViaHelper hands a helper that holds the loop a func literal that opens a transaction.
func (a *Application) EachViaHelper(ctx context.Context, ids []string) error {
	var failed error
	eachID(ids, func(id string) bool {
		failed = a.saveOnce(ctx, id) // want `Application.saveOnce opens a transaction in a loop in EachViaHelper`
		return failed == nil
	})
	return failed
}

func eachID(ids []string, take func(string) bool) {
	for _, id := range ids {
		if !take(id) {
			return
		}
	}
}

// EachViaPoolHelper hands a helper a func literal that the helper hands to a worker pool for each item.
func (a *Application) EachViaPoolHelper(ctx context.Context, ids []string) error {
	return runEach(ctx, ids, func(ctx context.Context, id string) error {
		return a.saveOnce(ctx, id) // want `Application.saveOnce opens a transaction in a loop in EachViaPoolHelper`
	})
}

func runEach(ctx context.Context, ids []string, work func(context.Context, string) error) error {
	pool := &workerpool.Pool{}
	for _, id := range ids {
		pool.Go(func(ctx context.Context) error { return work(ctx, id) })
	}
	return pool.Wait(ctx)
}

// EachViaPagedHelper hands a helper that passes its callback on to the one that holds the loop.
func (a *Application) EachViaPagedHelper(ctx context.Context, pages [][]string) error {
	return eachPaged(pages, func(id string) error {
		return a.saveOnce(ctx, id) // want `Application.saveOnce opens a transaction in a loop in EachViaPagedHelper`
	})
}

func eachPaged(pages [][]string, take func(string) error) error {
	var failed error
	for _, page := range pages {
		eachID(page, func(id string) bool {
			failed = take(id)
			return failed == nil
		})
	}
	return failed
}

// EachAcrossPackages hands a function of another package that runs its callback for each item.
func (a *Application) EachAcrossPackages(ctx context.Context, ids []string) error {
	return workerpool.Each(ctx, ids, func(ctx context.Context, id string) error {
		return a.saveOnce(ctx, id) // want `Application.saveOnce opens a transaction in a loop in EachAcrossPackages`
	})
}

// OnceViaHelper hands a helper that runs its callback once.
func (a *Application) OnceViaHelper(ctx context.Context, id string) error {
	return guarded(func() error {
		return a.saveOnce(ctx, id) // allowed: guarded runs it once
	})
}

func guarded(run func() error) error {
	if err := run(); err != nil {
		return errors.Join(errNotHeld, err)
	}
	return nil
}

// OnceAcrossPackages hands a function of another package that runs its callback once.
func (a *Application) OnceAcrossPackages(ctx context.Context, id string) error {
	return workerpool.Once(ctx, func(ctx context.Context) error {
		return a.saveOnce(ctx, id) // allowed: workerpool.Once runs it once
	})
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
