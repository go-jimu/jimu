package infrastructure

import "example.com/svc/internal/business/order/domain"

func orderFromDO(data *orderDO) (*domain.Order, error) {
	order := &domain.Order{ID: data.ID, Status: data.Status} // allowed
	if err := order.Validate(); err != nil {
		return nil, err
	}
	return order, nil
}

func orderFromDOUnchecked(data *orderDO) *domain.Order {
	return &domain.Order{ID: data.ID} // want `orderFromDOUnchecked restores domain.Order without calling Validate\(\)`
}
