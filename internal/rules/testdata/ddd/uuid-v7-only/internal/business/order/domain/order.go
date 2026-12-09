package domain

import (
	"github.com/google/uuid"
)

// Order is a fixture aggregate.
type Order struct {
	ID     string
	LineID uuid.UUID
}

// NewOrder creates an Order.
func NewOrder() Order {
	return Order{
		ID:     uuid.NewString(), // want `internal/business/order/domain calls uuid.NewString\. New IDs are UUIDv7`
		LineID: uuid.New(),       // want `internal/business/order/domain calls uuid.New\. New IDs are UUIDv7`
	}
}

// NewOrderV7 creates an Order with time-ordered IDs.
func NewOrderV7() Order {
	return Order{
		ID:     uuid.Must(uuid.NewV7()).String(), // allowed
		LineID: uuid.Must(uuid.NewV7()),          // allowed
	}
}

// ParseLine reads an existing ID.
func ParseLine(s string) (uuid.UUID, error) {
	return uuid.Parse(s) // allowed: parsing reads an ID that exists
}
