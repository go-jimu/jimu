package persistence

import (
	"context"

	"example.com/svc/internal/business/order/domain"
)

// SaveOrder persists an order through its repository.
func SaveOrder(ctx context.Context, orders domain.Repository, order *domain.Order) error {
	return orders.Save(ctx, order)
}

// VoidInvoices voids the invoices of an order.
func VoidInvoices(ctx context.Context, invoices domain.InvoiceRepository, orderID string) error {
	return invoices.Void(ctx, orderID)
}

// IssueInvoices issues a batch of invoices.
func IssueInvoices(ctx context.Context, invoices domain.InvoiceRepository, batch []*domain.Invoice) error {
	return invoices.Issue(ctx, batch)
}

// SaveEither persists an order through one of two repositories.
func SaveEither(ctx context.Context, orders, archive domain.Repository, order *domain.Order, archived bool) error {
	if archived {
		return archive.Save(ctx, order)
	}
	return orders.Save(ctx, order)
}

// SaveTwice persists an order through two repositories.
func SaveTwice(ctx context.Context, orders, archive domain.Repository, order *domain.Order) error {
	if err := archive.Save(ctx, order); err != nil {
		return err
	}
	return orders.Save(ctx, order)
}
