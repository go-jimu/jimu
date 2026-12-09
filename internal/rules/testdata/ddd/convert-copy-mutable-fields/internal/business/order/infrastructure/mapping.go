package infrastructure

import (
	"example.com/svc/internal/business/order/domain"
)

func rowFromOrder(order *domain.Order) (*orderDO, error) {
	data := &orderDO{
		ID:    order.ID,
		Lines: order.Lines, // want `rowFromOrder shares order.Lines \(\[\]string\) with its copy`
	}
	data.Lines = order.Lines // want `rowFromOrder shares order.Lines`
	return data, nil
}
