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
