// Package eventhandler reacts to order events.
package eventhandler

import (
	"context"

	"github.com/go-jimu/components/event/outbox"
	"github.com/go-jimu/components/transaction"
	"github.com/samber/oops"

	"example.com/svc/internal/business/order/domain"
)

// ReceiptPort is the Application Port that mails receipts.
type ReceiptPort interface {
	Send(ctx context.Context, orderID string) error
}

// Invoicing creates an invoice per placed order.
type Invoicing struct {
	tx       transaction.Transactor
	invoices domain.InvoiceRepository
	receipts ReceiptPort
}

// Handle saves the invoice and marks the record done in one transaction, the last thing it does.
func (h *Invoicing) Handle(ctx context.Context, placed domain.OrderPlaced) error {
	invoice := domain.NewInvoice(placed.OrderID)
	if err := h.receipts.Send(ctx, placed.OrderID); err != nil { // allowed: effects run before the completing transaction
		return err
	}
	err := h.tx.Within(ctx, func(ctx context.Context) error {
		if err := h.invoices.Save(ctx, invoice); err != nil {
			return err
		}
		return outbox.MarkDone(ctx) // allowed
	})
	if err != nil {
		return oops.Wrap(err) // allowed: wrapping the error has no effect
	}
	return nil
}

// HandleEarly marks the record done before the write in the same transaction.
func (h *Invoicing) HandleEarly(ctx context.Context, placed domain.OrderPlaced) error {
	invoice := domain.NewInvoice(placed.OrderID)
	return h.tx.Within(ctx, func(ctx context.Context) error {
		if err := outbox.MarkDone(ctx); err != nil { // allowed: the write commits with the progress
			return err
		}
		return h.invoices.Save(ctx, invoice)
	})
}

// HandleThenSend mails the receipt after the transaction that completes the event.
func (h *Invoicing) HandleThenSend(ctx context.Context, placed domain.OrderPlaced) error {
	invoice := domain.NewInvoice(placed.OrderID)
	if err := h.tx.Within(ctx, func(ctx context.Context) error {
		if err := h.invoices.Save(ctx, invoice); err != nil {
			return err
		}
		return outbox.MarkDone(ctx)
	}); err != nil {
		return err
	}
	return h.receipts.Send(ctx, placed.OrderID) // want `eventhandler.ReceiptPort.Send runs after the transaction that calls outbox.MarkDone`
}

// HandleOutside marks the record done without a transaction.
func (h *Invoicing) HandleOutside(ctx context.Context, placed domain.OrderPlaced) error {
	if err := h.invoices.Save(ctx, domain.NewInvoice(placed.OrderID)); err != nil {
		return err
	}
	return outbox.MarkDone(ctx) // want `outbox.MarkDone runs outside a transaction callback`
}
