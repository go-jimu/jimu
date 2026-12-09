// Package domain is the order context's model.
package domain

import (
	"context"
	"errors"

	"github.com/go-jimu/components/event"
)

// ErrConcurrentModification reports a Save that lost an optimistic-locking race.
var ErrConcurrentModification = errors.New("order: concurrent modification")

// OrderPlaced records a placed order.
type OrderPlaced struct {
	OrderID string `json:"order_id"`
}

// Kind names the event.
func (OrderPlaced) Kind() event.Kind { return "order.placed" }

// Order is an aggregate.
type Order struct {
	ID     string
	Status string
	Lines  []string
	Events event.Events
}

// NewOrder places an order.
func NewOrder(id string) (*Order, error) {
	o := &Order{ID: id}
	o.Events.Add(OrderPlaced{OrderID: id})
	return o, nil
}

// Pay pays the order.
func (o *Order) Pay() error {
	o.Status = "paid"
	return nil
}

// Paid reports whether the order is paid.
func (o *Order) Paid() bool { return o.Status == "paid" }

// Validate checks a restored order.
func (o *Order) Validate() error { return nil }

// Invoice is another aggregate.
type Invoice struct {
	ID     string
	Events event.Events
}

// NewInvoice creates an invoice.
func NewInvoice(id string) *Invoice { return &Invoice{ID: id} }

// Repository stores orders.
type Repository interface {
	Get(ctx context.Context, id string) (*Order, error)
	Save(ctx context.Context, order *Order) error
}

// InvoiceRepository stores invoices.
type InvoiceRepository interface {
	Find(ctx context.Context, orderID string) (*Invoice, error)
	Save(ctx context.Context, invoice *Invoice) error
}
