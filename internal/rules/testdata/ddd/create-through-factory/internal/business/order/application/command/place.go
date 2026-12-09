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

// Ship builds a value whose factory parses it.
func Ship(city string) domain.Address {
	return domain.Address{City: city} // want `domain.Address is built outside domain without its factory.*\(ParseAddress\)`
}

// ShipTo parses the address through its factory.
func ShipTo(line string) (domain.Address, error) {
	return domain.ParseAddress(line) // allowed
}

// Blank starts orders and emails from their zero values.
func Blank(id string) (*domain.Order, domain.Email, *domain.Order, domain.OrderDraft) {
	order := new(domain.Order)  // want `new\(domain.Order\) creates a zero domain.Order outside domain without its factory.*declare a value assigned later as \*domain.Order`
	var email domain.Email      // want `var email declares a zero domain.Email outside domain without its factory`
	var later *domain.Order     // allowed: a pointer filled in later
	var draft domain.OrderDraft // allowed: plain data
	draft.ID = id
	return order, email, later, draft
}
