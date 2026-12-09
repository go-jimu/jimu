// Package infrastructure stores orders.
package infrastructure

import (
	"context"

	"example.com/svc/internal/business/order/domain"
)

type orderRepository struct{}

var _ domain.Repository = (*orderRepository)(nil)

// NewOrderRepository creates the repository.
func NewOrderRepository() domain.Repository { // allowed
	return &orderRepository{}
}

func (r *orderRepository) Get(ctx context.Context, id string) (*domain.Order, error) { return nil, nil }

func (r *orderRepository) Save(ctx context.Context, order *domain.Order) error { return nil }

type invoiceRepository struct{}

// NewInvoiceRepository creates the repository.
func NewInvoiceRepository() domain.InvoiceRepository { // want `NewInvoiceRepository returns invoiceRepository, which has no compile-time assertion of its port`
	return &invoiceRepository{}
}

func (r *invoiceRepository) Save(ctx context.Context, invoice *domain.Invoice) error { return nil }

// AuditLog records audits.
type AuditLog struct{}

// NewAuditLog creates the log.
func NewAuditLog() *AuditLog { // want `NewAuditLog returns the concrete type AuditLog`
	return &AuditLog{}
}
