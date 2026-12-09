// Package eventhandler reacts to order events.
package eventhandler

import (
	"context"
	"errors"
	"log/slog"
	"time"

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

// HandleTimed logs how long the completing transaction took.
func (h *Invoicing) HandleTimed(ctx context.Context, placed domain.OrderPlaced) error {
	start := time.Now()
	invoice := domain.NewInvoice(placed.OrderID)
	err := h.tx.Within(ctx, func(ctx context.Context) error {
		if err := h.invoices.Save(ctx, invoice); err != nil {
			return err
		}
		return outbox.MarkDone(ctx)
	})
	slog.InfoContext(ctx, "invoice handled", "order_id", placed.OrderID, "elapsed", time.Since(start)) // allowed: logging and reading the clock have no effect
	return err
}

// HandleRetrying reloads and retries when the completing transaction loses a race.
func (h *Invoicing) HandleRetrying(ctx context.Context, placed domain.OrderPlaced) error {
	for {
		invoice, err := h.invoices.Find(ctx, placed.OrderID) // allowed: the loop returns here only when the transaction did not commit
		if err != nil {
			return err
		}
		err = h.tx.Within(ctx, func(ctx context.Context) error {
			if err := h.invoices.Save(ctx, invoice); err != nil {
				return err
			}
			return outbox.MarkDone(ctx)
		})
		if !errors.Is(err, domain.ErrConcurrentModification) {
			return err
		}
	}
}

// HandleThenNotify mails the receipt through a helper after the completing transaction.
func (h *Invoicing) HandleThenNotify(ctx context.Context, placed domain.OrderPlaced) error {
	invoice := domain.NewInvoice(placed.OrderID)
	if err := h.tx.Within(ctx, func(ctx context.Context) error {
		if err := h.invoices.Save(ctx, invoice); err != nil {
			return err
		}
		return outbox.MarkDone(ctx)
	}); err != nil {
		return err
	}
	return h.notify(ctx, placed.OrderID) // want `eventhandler.Invoicing.notify runs after the transaction that calls outbox.MarkDone`
}

// HandleValueThenSend passes MarkDone itself as the callback and mails the receipt afterwards.
func (h *Invoicing) HandleValueThenSend(ctx context.Context, placed domain.OrderPlaced) error {
	if err := h.tx.Within(ctx, outbox.MarkDone); err != nil {
		return err
	}
	return h.receipts.Send(ctx, placed.OrderID) // want `eventhandler.ReceiptPort.Send runs after the transaction that calls outbox.MarkDone`
}

// HandleSendThenValue mails the receipt and then passes MarkDone itself as the completing callback.
func (h *Invoicing) HandleSendThenValue(ctx context.Context, placed domain.OrderPlaced) error {
	if err := h.receipts.Send(ctx, placed.OrderID); err != nil { // allowed: effects run before the completing transaction
		return err
	}
	return h.tx.Within(ctx, outbox.MarkDone)
}

func (h *Invoicing) notify(ctx context.Context, orderID string) error {
	return h.receipts.Send(ctx, orderID)
}
