package infrastructure

import (
	"context"

	"example.com/svc/internal/business/order/domain"
)

func orderToDO(order *domain.Order) *orderDO {
	return &orderDO{ID: order.ID, Status: order.Status} // allowed
}

func orderFromStore(ctx context.Context, orders domain.Repository, id string) (*orderDO, error) { // want `convert.go holds domain.Repository`
	order, err := orders.Get(ctx, id) // want `convert.go calls domain.Repository.Get`
	if err != nil {
		return nil, err
	}
	return orderToDO(order), nil
}
