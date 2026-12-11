// Package domain is the order model.
package domain

// Credentials is the Domain-owned Port to billing.
type Credentials interface {
	Reveal(id string) (string, error)
}
