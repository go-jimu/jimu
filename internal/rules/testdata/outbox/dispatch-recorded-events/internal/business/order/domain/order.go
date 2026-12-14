package domain

import (
	"context"

	"github.com/go-jimu/components/event"
)

// OrderPlaced records a placed order.
type OrderPlaced struct {
	OrderID string `json:"order_id"`
}

// Kind names the event.
func (OrderPlaced) Kind() event.Kind { return "order.placed" }

// Order is an aggregate.
type Order struct {
	ID     string
	Name   string
	Events event.Events
}

// NewOrder creates an order and records OrderPlaced.
func NewOrder(id string) (*Order, error) {
	o := &Order{ID: id}
	o.Events.Add(OrderPlaced{OrderID: id})
	return o, nil
}

// Rename changes the name without recording events.
func (o *Order) Rename(name string) {
	o.Name = name
}

// Repository stores orders.
type Repository interface {
	Get(ctx context.Context, id string) (*Order, error)
	Save(ctx context.Context, order *Order) error
}
