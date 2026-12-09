// Package application holds the order use cases.
package application

import "example.com/svc/internal/business/order/domain"

// OrderDTO is what the use cases return.
type OrderDTO struct {
	ID     string
	Status string
}

func toDTO(o *domain.Order) OrderDTO {
	return OrderDTO{ID: o.ID, Status: o.Status} // allowed
}

func fromDTO(d OrderDTO) *domain.Order { // want `fromDTO assembles domain.Order from an application type`
	o, _ := domain.NewOrder(d.ID)
	return o
}
