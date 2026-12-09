// Package application holds the order use cases.
package application

import "example.com/svc/internal/business/order/domain"

// Line is a use case's result.
type Line struct {
	Name string
}

// Pay changes the order through its method.
func Pay(order *domain.Order) error {
	result := Line{}
	result.Name = order.ID // allowed
	_ = result
	return order.Pay() // allowed
}

// Force changes the order's fields directly.
func Force(order *domain.Order) *string {
	order.Status = "paid"    // want `assigns domain.Order.Status outside domain`
	order.Lines[0] = "first" // want `assigns domain.Order.Lines outside domain`
	return &order.ID         // want `takes the address of domain.Order.ID outside domain`
}

// Move changes an address parsed by its factory.
func Move(addr *domain.Address, city string) {
	addr.City = city // want `assigns domain.Address.City outside domain`
}

// Discount adjusts plain data that only domain operations combine.
func Discount(m *domain.Money) {
	m.Cents -= 10 // allowed: Money has no factory, Sum is an operation
}
