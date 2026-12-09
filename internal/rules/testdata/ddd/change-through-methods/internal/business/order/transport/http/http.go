// Package http serves orders.
package http

import "example.com/svc/internal/business/order/domain"

// Draft fills the factory's parameter type, which is plain data.
func Draft(id string) domain.OrderDraft {
	var d domain.OrderDraft
	d.ID = id // allowed: plain data, with no factory or Validate
	return d
}

// Rename changes a value with a factory from transport.
func Rename(c *domain.Customer) {
	c.Name = "x" // want `assigns domain.Customer.Name outside domain`
}
