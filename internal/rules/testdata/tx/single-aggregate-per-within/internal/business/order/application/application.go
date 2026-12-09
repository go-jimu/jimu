// Package application holds the order use cases.
package application

import (
	"context"

	"github.com/go-jimu/components/event"
	"github.com/go-jimu/components/transaction"

	"example.com/svc/internal/business/order/domain"
)

// Application runs the order use cases.
type Application struct {
	tx         transaction.Transactor
	orders     domain.Repository
	invoices   domain.InvoiceRepository
	dispatcher event.Dispatcher
}

// Pay saves one aggregate per transaction.
func (a *Application) Pay(ctx context.Context, id string) error {
	order, err := a.orders.Get(ctx, id)
	if err != nil {
		return err
	}
	if err := order.Pay(); err != nil {
		return err
	}
	return a.tx.Within(ctx, func(ctx context.Context) error {
		if err := a.orders.Save(ctx, order); err != nil { // allowed
			return err
		}
		return a.dispatcher.DispatchAll(ctx, order.Events.Drain())
	})
}

// PayAndInvoice saves the invoice from a helper in the same transaction.
func (a *Application) PayAndInvoice(ctx context.Context, id string) error {
	order, err := a.orders.Get(ctx, id)
	if err != nil {
		return err
	}
	if err := order.Pay(); err != nil {
		return err
	}
	invoice := domain.NewInvoice(id)
	return a.tx.Within(ctx, func(ctx context.Context) error {
		if err := a.orders.Save(ctx, order); err != nil {
			return err
		}
		return a.invoice(ctx, invoice)
	})
}

func (a *Application) invoice(ctx context.Context, invoice *domain.Invoice) error {
	return a.invoices.Save(ctx, invoice) // want `a second Repository Save runs on the same path of the transaction`
}

// Settle saves the order when it is paid and an invoice otherwise, one aggregate per run.
func (a *Application) Settle(ctx context.Context, id string) error {
	order, err := a.orders.Get(ctx, id)
	if err != nil {
		return err
	}
	return a.tx.Within(ctx, func(ctx context.Context) error {
		if order.Paid() {
			return a.orders.Save(ctx, order) // allowed: the branches exclude each other
		}
		return a.invoices.Save(ctx, domain.NewInvoice(id)) // allowed: the branches exclude each other
	})
}

// PayAll pays a batch of orders in one transaction.
func (a *Application) PayAll(ctx context.Context, ids []string) error {
	orders := make([]*domain.Order, 0, len(ids))
	for _, id := range ids {
		order, err := a.orders.Get(ctx, id)
		if err != nil {
			return err
		}
		if err := order.Pay(); err != nil {
			return err
		}
		orders = append(orders, order)
	}
	return a.tx.Within(ctx, func(ctx context.Context) error {
		for _, order := range orders {
			if err := a.orders.Save(ctx, order); err != nil { // want `Repository Save runs in a loop inside the transaction`
				return err
			}
		}
		return nil
	})
}
