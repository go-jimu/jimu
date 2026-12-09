package infrastructure

import (
	"context"
	"os"

	"example.com/svc/internal/business/order/domain"
)

func orderToDO(order *domain.Order) *orderDO {
	return &orderDO{ID: order.ID, Status: order.Status} // allowed
}

var store domain.Repository

func orderLoaded(data *orderDO) (*domain.Order, error) {
	orders := store                                         // want `orderLoaded holds domain.Repository`
	order, err := orders.Get(context.Background(), data.ID) // want `orderLoaded calls domain.Repository.Get`
	if err != nil {
		return nil, err
	}
	return order, nil
}

func orderWithParent(order *domain.Order, orders domain.Repository) (*orderDO, error) {
	parent, err := orders.Get(context.Background(), order.ID) // allowed: a helper taking a repository is no mapping
	if err != nil {
		return nil, err
	}
	return orderToDO(parent), nil
}

// replay is a repository method: its receiver is the repository, so it is no mapping.
func (r *orderRepository) replay(data *orderDO) *domain.Order {
	_, _ = os.ReadFile(data.ID) // allowed
	return &domain.Order{ID: data.ID}
}

// Get is a repository method: it takes a ctx, so it is no mapping.
func (r *repository) Get(ctx context.Context, id string) (*domain.Order, error) {
	data, err := r.load(ctx, id) // allowed
	if err != nil {
		return nil, err
	}
	return &domain.Order{ID: data.ID}, nil
}
