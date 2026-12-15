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

func orderToDOShared(order *domain.Order) *orderDO {
	data := &orderDO{
		ID:    order.ID,
		Lines: order.Lines, // want `orderToDOShared shares order.Lines \(\[\]string\) with its copy`
	}
	data.Lines = order.Lines // want `orderToDOShared shares order.Lines`
	return data
}

func withTags(order *domain.Order, tags map[string]string) *orderDO {
	data := orderToDO(order)
	data.Tags = tags // allowed: a function also taking plain values is no mapping
	return data
}

func orderToDOClonedAfterRead(order *domain.Order) *orderDO {
	lines := order.Lines
	lines = slices.Clone(lines)
	return &orderDO{
		ID:    order.ID,
		Lines: lines, // allowed: reassigned with a cloned slice before returning
	}
}

func orderToDOFromGroup(order *domain.Order) *orderDO {
	data := &orderDO{ID: order.ID}
	for _, lines := range order.Groups {
		data.Lines = lines // want `orderToDOFromGroup shares lines`
	}
	return data
}
