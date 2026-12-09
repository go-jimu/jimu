// Package command holds the order commands.
package command

import "example.com/svc/internal/business/order/domain"

// Draft builds the factory's parameter type, which is plain data.
func Draft(id, email string) domain.OrderDraft {
	return domain.OrderDraft{ID: id} // allowed: plain data, with no factory or Validate
}

// Email converts a string into a value type with invariants.
func Email(s string) domain.Email {
	return domain.Email(s) // want `domain.Email is built outside domain without its factory`
}

// Customer builds a value with a factory as a literal.
func Customer(name string) *domain.Customer {
	return &domain.Customer{Name: name} // want `domain.Customer is built outside domain without its factory.*NewCustomer`
}
