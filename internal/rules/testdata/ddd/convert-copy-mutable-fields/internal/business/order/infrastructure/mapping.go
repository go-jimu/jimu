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

func orderToDOBuilt(order *domain.Order) *orderDO {
	lines := make([]string, 0, len(order.Lines))
	for _, line := range order.Lines {
		lines = append(lines, line)
	}
	data := &orderDO{ID: order.ID, Lines: lines} // allowed: a slice the mapping builds shares nothing with its input
	data.Lines = lines                           // allowed
	return data
}

func orderToDOAliased(order *domain.Order) *orderDO {
	lines := order.Lines
	return &orderDO{ID: order.ID, Lines: lines} // want `orderToDOAliased shares lines \(\[\]string\) with its copy`
}

type orderRecord struct {
	Lines []string
}

func orderToDOEncoded(order *domain.Order) *orderDO {
	record := orderRecord{Lines: order.Lines} // allowed: the record is encoded here and is no part of the data object
	return &orderDO{ID: order.ID + encode(record)}
}

func encode(orderRecord) string { return "" }
