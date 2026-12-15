// Package reaction reacts to order events.
package reaction

import (
	"context"

	"example.com/svc/internal/business/order/domain"
)

// Invoicing creates invoices.
type Invoicing struct{}

// NewInvoicing creates the handler.
func NewInvoicing() *Invoicing { return &Invoicing{} }

// Name keys the handler's records.
func (*Invoicing) Name() string { return "order.invoicing" }

// Handle handles the event.
func (h *Invoicing) Handle(ctx context.Context, placed domain.OrderPlaced) error { return nil }

// Shipping ships orders.
type Shipping struct{}

// NewShipping creates the handler.
func NewShipping() *Shipping { return &Shipping{} }

// Name keys the handler's records.
func (*Shipping) Name() string { return "order.shipping" }

// Handle handles the event.
func (h *Shipping) Handle(ctx context.Context, placed domain.OrderPlaced) error { return nil }

// Receipts handles events when wrapped into a binding adapter.
type Receipts struct{}

// NewReceipts creates the underlying handler.
func NewReceipts() *Receipts { return &Receipts{} }

// Handle handles the event.
func (h *Receipts) Handle(ctx context.Context, placed domain.OrderPlaced) error { return nil }

// ReceiptAdapter wraps Receipts for outbox binding.
type ReceiptAdapter struct{ inner *Receipts }

// NewReceiptAdapter wraps Receipts.
func NewReceiptAdapter(inner *Receipts) *ReceiptAdapter { return &ReceiptAdapter{inner: inner} }

// Handle delegates to the wrapped handler.
func (a *ReceiptAdapter) Handle(ctx context.Context, placed domain.OrderPlaced) error {
	return a.inner.Handle(ctx, placed)
}
