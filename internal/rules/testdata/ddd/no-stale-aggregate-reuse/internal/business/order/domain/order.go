// Package domain is the order context's model.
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

// Rename renames the order.
func (o *Order) Rename() { o.Status = "renamed" }

// Audit hands the order's ID to log; its value receiver reads a copy.
func (o Order) Audit(log func(string)) { log(o.ID) }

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
	Remove(ctx context.Context, order *Order) error
}

// InvoiceRepository stores invoices.
type InvoiceRepository interface {
	Save(ctx context.Context, invoice *Invoice) error
}
