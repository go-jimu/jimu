package infrastructure

import (
	"example.com/svc/internal/business/order/domain"
)

func rowFromOrder(order *domain.Order, tags map[string]string) *orderDO {
	data := &orderDO{
		ID:    order.ID,
		Lines: order.Lines, // want `rowFromOrder shares order.Lines \(\[\]string\) with its copy`
	}
	data.Tags = tags // want `rowFromOrder shares tags`
	return data
}
