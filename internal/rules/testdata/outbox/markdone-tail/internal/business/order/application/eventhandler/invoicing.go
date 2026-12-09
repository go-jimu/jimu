// Package eventhandler reacts to order events.
package eventhandler

import (
	"context"

	"github.com/go-jimu/components/event/outbox"
	"github.com/go-jimu/components/transaction"
	"github.com/samber/oops"

	"example.com/svc/internal/business/order/domain"
)

// Invoicing creates an invoice per placed order.
type Invoicing struct {
	tx       transaction.Transactor
	invoices domain.InvoiceRepository
}

// Handle saves the invoice, then marks the record done, in one transaction.
func (h *Invoicing) Handle(ctx context.Context, placed domain.OrderPlaced) error {
	invoice := domain.NewInvoice(placed.OrderID)
	return h.tx.Within(ctx, func(ctx context.Context) error {
		if err := h.invoices.Save(ctx, invoice); err != nil {
			return err
		}
		if err := outbox.MarkDone(ctx); err != nil { // allowed
			return oops.Wrap(err)
		}
		return nil
	})
}

// HandleEarly marks the record done before the write.
func (h *Invoicing) HandleEarly(ctx context.Context, placed domain.OrderPlaced) error {
	invoice := domain.NewInvoice(placed.OrderID)
	return h.tx.Within(ctx, func(ctx context.Context) error {
		if err := outbox.MarkDone(ctx); err != nil { // want `more calls follow outbox.MarkDone in the transaction callback`
			return err
		}
		return h.invoices.Save(ctx, invoice)
	})
}

// HandleOutside marks the record done without a transaction.
func (h *Invoicing) HandleOutside(ctx context.Context, placed domain.OrderPlaced) error {
	if err := h.invoices.Save(ctx, domain.NewInvoice(placed.OrderID)); err != nil {
		return err
	}
	return outbox.MarkDone(ctx) // want `outbox.MarkDone runs outside a transaction callback`
}
