package application

import (
	"context"

	"example.com/svc/internal/business/order/application/persistence"
	"example.com/svc/internal/business/order/domain"
)

// SaveEitherAcrossPackages saves once through a helper of another package that saves on either branch.
func (a *Application) SaveEitherAcrossPackages(ctx context.Context, id string, archived bool) error {
	order, err := a.orders.Get(ctx, id)
	if err != nil {
		return err
	}
	return a.tx.Within(ctx, func(ctx context.Context) error {
		return persistence.SaveEither(ctx, a.orders, a.orders, order, archived) // allowed: one Save on each path
	})
}

// SaveEitherInPackage saves once through a helper of this package that saves on either branch.
func (a *Application) SaveEitherInPackage(ctx context.Context, id string, archived bool) error {
	order, err := a.orders.Get(ctx, id)
	if err != nil {
		return err
	}
	return a.tx.Within(ctx, func(ctx context.Context) error {
		return a.saveEither(ctx, order, archived) // allowed: one Save on each path
	})
}

func (a *Application) saveEither(ctx context.Context, order *domain.Order, archived bool) error {
	if archived {
		return a.orders.Save(ctx, order)
	}
	return a.orders.Save(ctx, order)
}

// SaveTwiceAcrossPackages saves twice through a helper of another package.
func (a *Application) SaveTwiceAcrossPackages(ctx context.Context, id string) error {
	order, err := a.orders.Get(ctx, id)
	if err != nil {
		return err
	}
	return a.tx.Within(ctx, func(ctx context.Context) error {
		return persistence.SaveTwice(ctx, a.orders, a.orders, order) // want `a second Repository write runs on the same path of the transaction`
	})
}

// SaveTwiceInPackage saves twice through a helper of this package.
func (a *Application) SaveTwiceInPackage(ctx context.Context, id string) error {
	order, err := a.orders.Get(ctx, id)
	if err != nil {
		return err
	}
	return a.tx.Within(ctx, func(ctx context.Context) error {
		return a.saveTwice(ctx, order)
	})
}

func (a *Application) saveTwice(ctx context.Context, order *domain.Order) error {
	if err := a.orders.Save(ctx, order); err != nil {
		return err
	}
	return a.orders.Save(ctx, order) // want `a second Repository write runs on the same path of the transaction`
}
