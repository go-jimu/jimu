package infrastructure

import (
	"errors"

	"example.com/svc/internal/business/order/domain"
)

func orderFromDO(data *orderDO) (*domain.Order, error) {
	if data.ID == "" {
		return nil, errors.New("order row without id")
	}
	return &domain.Order{ID: data.ID, Status: data.Status}, nil // allowed: infrastructure restores persisted state and checks its structure
}

func validatedOrderFromDO(data *orderDO) (*domain.Order, error) {
	order := &domain.Order{ID: data.ID, Status: data.Status} // allowed: calling Validate on a restored value is optional
	if err := order.Validate(); err != nil {
		return nil, err
	}
	return order, nil
}

func emptyOrder() *domain.Order {
	return new(domain.Order) // allowed: infrastructure restores field by field
}
