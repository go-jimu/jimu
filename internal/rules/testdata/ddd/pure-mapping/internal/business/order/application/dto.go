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

func fromDTO(d OrderDTO) (*domain.Order, error) { // allowed: creating through the factory is creation
	return domain.NewOrder(d.ID)
}

func restoredFromDTO(d OrderDTO) *domain.Order { // want `restoredFromDTO assembles domain.Order from an application type.*create it through its factory \(NewOrder\)`
	return &domain.Order{ID: d.ID, Status: d.Status}
}

// Application runs the order use cases.
type Application struct {
	orders domain.Repository
}

// NewApplication takes the ports the use cases need.
func NewApplication(orders domain.Repository) *Application { // allowed: a constructor taking a port maps no model
	return &Application{orders: orders}
}

// Placement is a command input.
type Placement struct {
	Cents int64
}

// Total creates a value object from the command through its factory.
func (p Placement) Total() domain.Money { // allowed: a value object created through its factory
	return domain.NewMoney(p.Cents)
}
