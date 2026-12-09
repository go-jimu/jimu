package infrastructure

import (
	"slices"

	"example.com/svc/internal/business/order/domain"
)

func orderToDO(order *domain.Order) *orderDO {
	return &orderDO{
		ID:    order.ID,                  // allowed
		Lines: slices.Clone(order.Lines), // allowed
	}
}

func orderToDOShared(order *domain.Order, tags map[string]string) *orderDO {
	data := &orderDO{
		ID:    order.ID,
		Lines: order.Lines, // want `orderToDOShared shares order.Lines \(\[\]string\) with its copy`
	}
	data.Tags = tags // want `orderToDOShared shares tags`
	return data
}
