package infrastructure

import (
	"context"

	"example.com/svc/internal/business/order/domain"
)

func orderToDO(order *domain.Order) *orderDO {
	return &orderDO{ID: order.ID, Status: order.Status} // allowed
}

func orderFromStore(orders domain.Repository, id string) (*orderDO, error) { // want `orderFromStore holds domain.Repository`
	order, err := orders.Get(context.Background(), id) // want `orderFromStore calls domain.Repository.Get`
	if err != nil {
		return nil, err
	}
	return orderToDO(order), nil
}

// Get is a repository method: it takes a ctx, so it is no mapping.
func (r *repository) Get(ctx context.Context, id string) (*domain.Order, error) {
	data, err := r.load(ctx, id) // allowed
	if err != nil {
		return nil, err
	}
	return &domain.Order{ID: data.ID}, nil
}
