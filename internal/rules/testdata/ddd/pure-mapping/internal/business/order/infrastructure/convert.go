package infrastructure

import (
	"context"

	"example.com/svc/internal/business/order/domain"
)

func orderToDO(order *domain.Order) *orderDO {
	return &orderDO{ID: order.ID, Status: order.Status} // allowed
}

func orderWithParent(order *domain.Order, orders domain.Repository) (*orderDO, error) { // want `orderWithParent holds domain.Repository`
	parent, err := orders.Get(context.Background(), order.ID) // want `orderWithParent calls domain.Repository.Get`
	if err != nil {
		return nil, err
	}
	return orderToDO(parent), nil
}

// Get is a repository method: it takes a ctx, so it is no mapping.
func (r *repository) Get(ctx context.Context, id string) (*domain.Order, error) {
	data, err := r.load(ctx, id) // allowed
	if err != nil {
		return nil, err
	}
	return &domain.Order{ID: data.ID}, nil
}
