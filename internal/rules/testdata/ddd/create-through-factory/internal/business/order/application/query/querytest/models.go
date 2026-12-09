// Package querytest builds read models for tests.
package querytest

import "example.com/svc/internal/business/order/domain"

// Customer builds a customer as a literal for tests.
func Customer() *domain.Customer {
	return &domain.Customer{Name: "x"} // allowed: test support packages are exempt
}
