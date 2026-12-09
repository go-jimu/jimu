// Package order wires the order context.
package order

import (
	"github.com/go-jimu/components/message"

	"example.com/svc/internal/business/order/infrastructure/publication"
)

// BindPublications passes the runtime's publisher to the order publications.
func BindPublications(publisher message.Publisher) error { // allowed: the root package wires the publisher into its binding
	return publication.Bind(publisher)
}
