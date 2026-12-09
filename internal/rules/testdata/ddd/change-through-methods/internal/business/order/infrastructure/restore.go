// Package infrastructure stores orders.
package infrastructure

import "example.com/svc/internal/business/order/domain"

// restore fills a restored order field by field.
func restore(id string) (*domain.Order, error) {
	o := new(domain.Order)
	o.ID = id // allowed: infrastructure restores persisted state
	return o, o.Validate()
}
