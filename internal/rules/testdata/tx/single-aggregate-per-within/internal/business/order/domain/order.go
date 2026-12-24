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

// Validate checks a restored order.
func (o *Order) Validate() error { return nil }

// Invoice is another aggregate.
type Invoice struct {
	ID     string
	Events event.Events
}

// NewInvoice creates an invoice.
func NewInvoice(id string) *Invoice { return &Invoice{ID: id} }

// Refusal is the fact that an order's payment was refused.
type Refusal struct {
	OrderID string
	Reason  string
}

// Repository stores orders.
type Repository interface {
	Get(ctx context.Context, id string) (*Order, error)
	Claim(ctx context.Context, id string) (bool, error)
	Save(ctx context.Context, order *Order) error
	Discard(ctx context.Context, order *Order) error
	RecordRefusal(ctx context.Context, refusal Refusal) error
	RecordRefusals(ctx context.Context, refusals []Refusal) error
}

// InvoiceRepository stores invoices.
type InvoiceRepository interface {
	Save(ctx context.Context, invoice *Invoice) error
	Void(ctx context.Context, orderID string) error
	Issue(ctx context.Context, invoices []*Invoice) error
}

// Saver writes an order.
type Saver interface {
	Save(ctx context.Context, order *Order) error
}

// ArchiveRepository stores archived orders through the Saver it embeds.
type ArchiveRepository interface {
	Saver
}
