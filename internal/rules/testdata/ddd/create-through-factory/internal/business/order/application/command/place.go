// Package command holds the order commands.
package command

import (
	"errors"

	"example.com/svc/internal/business/order/domain"
)

var errEmpty = errors.New("empty address")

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
	order := new(domain.Order)  // want `new\(domain.Order\) creates a zero domain.Order outside domain without its factory.*where its inputs are known`
	var email domain.Email      // allowed: a variable a factory assigns later
	var later *domain.Order     // allowed: a pointer filled in later
	var draft domain.OrderDraft // allowed: plain data
	draft.ID = id
	return order, email, later, draft
}

// Destination assigns the address from its factory on every path.
func Destination(line string, home bool) (domain.Address, error) {
	var addr domain.Address // allowed: every path assigns it from the factory
	var err error
	if home {
		addr, err = domain.ParseAddress("home")
	} else {
		addr, err = domain.ParseAddress(line)
	}
	return addr, err
}

// Unset starts an address from an empty literal.
func Unset() domain.Address {
	return domain.Address{} // want `domain.Address is built outside domain without its factory`
}

// Total combines Money values with a domain operation.
func Total(a, b domain.Money) domain.Money {
	extra := domain.Money{Cents: 50} // allowed: Sum takes Money, so it is an operation and Money has no factory
	return domain.Sum(domain.Sum(a, b), extra)
}

func parsed(raw string) (domain.Address, error) {
	if raw == "" {
		return domain.Address{}, errEmpty // allowed: the zero value beside an error is no value the caller uses
	}
	address, err := domain.ParseAddress(raw)
	if err != nil {
		return domain.Address{}, err // allowed
	}
	if address == (domain.Address{}) { // allowed: a zero value to compare with creates nothing
		return domain.Address{}, nil // want `domain.Address is built outside domain without its factory`
	}
	return address, nil
}
