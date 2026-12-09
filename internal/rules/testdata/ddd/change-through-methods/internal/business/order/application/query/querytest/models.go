// Package querytest builds read models for tests.
package querytest

import "example.com/svc/internal/business/order/domain"

// Rename sets a field for tests.
func Rename(c *domain.Customer) {
	c.Name = "x" // allowed: test support packages are exempt
}
