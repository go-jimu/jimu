package domain

import "errors"

// Email is a value type with invariants.
type Email string

// Validate checks the address.
func (e Email) Validate() error {
	if e == "" {
		return errors.New("empty email")
	}
	return nil
}

// OrderDraft is the plain parameter type of NewOrder.
type OrderDraft struct {
	ID    string
	Email Email
}

// Customer has a factory.
type Customer struct {
	Name string
}

// NewCustomer creates a customer.
func NewCustomer(name string) *Customer { return &Customer{Name: name} }

// Address is a value type whose factory parses it.
type Address struct {
	City string
}

// ParseAddress parses an address line.
func ParseAddress(line string) (Address, error) {
	if line == "" {
		return Address{}, errors.New("empty address")
	}
	return Address{City: line}, nil
}

// Money is plain data that domain operations combine.
type Money struct {
	Cents int64
}

// Sum adds two amounts; it takes Money, so it is an operation, not a factory.
func Sum(a, b Money) Money { return Money{Cents: a.Cents + b.Cents} }
