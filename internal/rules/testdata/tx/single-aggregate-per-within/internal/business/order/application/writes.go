package application

import (
	"context"

	"github.com/go-jimu/components/transaction"

	"example.com/svc/internal/business/order/application/persistence"
	"example.com/svc/internal/business/order/domain"
)

// AuditEntry is a line of the audit trail.
type AuditEntry struct{ OrderID string }

// AuditRepository appends to the audit trail.
type AuditRepository interface {
	Append(ctx context.Context, entry *AuditEntry) error
}

// Removal runs the use cases whose Repository writes carry the business's names.
type Removal struct {
	tx       transaction.Transactor
	orders   domain.Repository
	invoices domain.InvoiceRepository
	audit    AuditRepository
}

// Discard removes one order and records facts beside it.
func (r *Removal) Discard(ctx context.Context, order *domain.Order, refusal domain.Refusal) error {
	return r.tx.Within(ctx, func(ctx context.Context) error {
		if _, err := r.orders.Claim(ctx, order.ID); err != nil { // allowed: a method that returns data reads or locks
			return err
		}
		if err := r.orders.RecordRefusal(ctx, refusal); err != nil { // allowed: a value is a fact beside the aggregate
			return err
		}
		if err := r.audit.Append(ctx, &AuditEntry{OrderID: order.ID}); err != nil { // allowed: a Repository declared in application stores no aggregate
			return err
		}
		return r.orders.Discard(ctx, order) // allowed: the one Repository write
	})
}

// DiscardWithInvoices removes an order and voids its invoices by the order's ID.
func (r *Removal) DiscardWithInvoices(ctx context.Context, order *domain.Order) error {
	return r.tx.Within(ctx, func(ctx context.Context) error {
		if err := r.orders.Discard(ctx, order); err != nil {
			return err
		}
		return r.invoices.Void(ctx, order.ID) // want `a second Repository write runs on the same path of the transaction`
	})
}

// DiscardAndIssue removes an order and issues the invoices that replace it.
func (r *Removal) DiscardAndIssue(ctx context.Context, order *domain.Order, invoices []*domain.Invoice) error {
	return r.tx.Within(ctx, func(ctx context.Context) error {
		if err := r.orders.Discard(ctx, order); err != nil {
			return err
		}
		return r.invoices.Issue(ctx, invoices) // want `domain.InvoiceRepository.Issue writes several aggregates inside the transaction`
	})
}

// IssueAll issues a batch of invoices through one Repository write.
func (r *Removal) IssueAll(ctx context.Context, invoices []*domain.Invoice, refusals []domain.Refusal) error {
	return r.tx.Within(ctx, func(ctx context.Context) error {
		if err := r.orders.RecordRefusals(ctx, refusals); err != nil { // allowed: a list of values is facts beside the aggregate
			return err
		}
		return r.invoices.Issue(ctx, invoices) // want `domain.InvoiceRepository.Issue writes several aggregates inside the transaction. The transaction spans every aggregate of a list, .* Commit each item in a use case of its own`
	})
}

// IssueAcrossPackages issues a batch of invoices through a helper of another package.
func (r *Removal) IssueAcrossPackages(ctx context.Context, invoices []*domain.Invoice) error {
	return r.tx.Within(ctx, func(ctx context.Context) error {
		return persistence.IssueInvoices(ctx, r.invoices, invoices) // want `a second Repository write runs on the same path of the transaction`
	})
}

// DiscardAll removes a batch of orders in one transaction.
func (r *Removal) DiscardAll(ctx context.Context, orders []*domain.Order) error {
	return r.tx.Within(ctx, func(ctx context.Context) error {
		for _, order := range orders {
			if err := r.orders.Discard(ctx, order); err != nil { // want `a Repository write runs in a loop inside the transaction. The transaction spans every aggregate of a list, `
				return err
			}
		}
		return nil
	})
}

// DiscardAcrossPackages removes an order whose invoices a helper of another package voids.
func (r *Removal) DiscardAcrossPackages(ctx context.Context, order *domain.Order) error {
	return r.tx.Within(ctx, func(ctx context.Context) error {
		if err := persistence.VoidInvoices(ctx, r.invoices, order.ID); err != nil {
			return err
		}
		return r.orders.Discard(ctx, order) // want `a second Repository write runs on the same path of the transaction`
	})
}
