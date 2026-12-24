// Package application holds the order use cases.
package application

import (
	"context"

	"github.com/go-jimu/components/event"
	"github.com/go-jimu/components/transaction"

	"example.com/svc/internal/business/order/application/persistence"
	"example.com/svc/internal/business/order/domain"
)

// Application runs the order use cases.
type Application struct {
	tx         transaction.Transactor
	orders     domain.Repository
	invoices   domain.InvoiceRepository
	archive    domain.ArchiveRepository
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
		return a.invoice(ctx, invoice) // want `a second Repository write runs on the same path of the transaction`
	})
}

// ArchiveAndInvoice saves the invoice from the helper another use case saves it from, and is reported for itself.
func (a *Application) ArchiveAndInvoice(ctx context.Context, order *domain.Order) error {
	invoice := domain.NewInvoice(order.ID)
	return a.tx.Within(ctx, func(ctx context.Context) error {
		if err := a.archive.Save(ctx, order); err != nil {
			return err
		}
		return a.invoice(ctx, invoice) // want `a second Repository write runs on the same path of the transaction`
	})
}

func (a *Application) invoice(ctx context.Context, invoice *domain.Invoice) error {
	return a.invoices.Save(ctx, invoice) // allowed: each transaction that saves a second aggregate through invoice is reported at its call
}

// InvoiceBoth runs in its transaction a helper that saves twice, which is reported where the second Save is.
func (a *Application) InvoiceBoth(ctx context.Context, order *domain.Order) error {
	return a.tx.Within(ctx, func(ctx context.Context) error {
		return a.archiveAndSave(ctx, order) // allowed: the second Save is archiveAndSave's
	})
}

func (a *Application) archiveAndSave(ctx context.Context, order *domain.Order) error {
	if err := a.archive.Save(ctx, order); err != nil {
		return err
	}
	return a.orders.Save(ctx, order) // want `a second Repository write runs on the same path of the transaction`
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
			if err := a.orders.Save(ctx, order); err != nil { // want `a Repository write runs in a loop inside the transaction`
				return err
			}
		}
		return nil
	})
}

// PayAndArchive saves the order to the archive and the order store in one transaction.
func (a *Application) PayAndArchive(ctx context.Context, id string) error {
	order, err := a.orders.Get(ctx, id)
	if err != nil {
		return err
	}
	return a.tx.Within(ctx, func(ctx context.Context) error {
		if err := a.archive.Save(ctx, order); err != nil {
			return err
		}
		return a.orders.Save(ctx, order) // want `a second Repository write runs on the same path of the transaction`
	})
}

// InvoiceAll saves one invoice per order through a helper.
func (a *Application) InvoiceAll(ctx context.Context, ids []string) error {
	return a.tx.Within(ctx, func(ctx context.Context) error {
		for _, id := range ids {
			if err := a.saveInvoice(ctx, domain.NewInvoice(id)); err != nil { // want `a Repository write runs in a loop inside the transaction`
				return err
			}
		}
		return nil
	})
}

func (a *Application) saveInvoice(ctx context.Context, invoice *domain.Invoice) error {
	return a.invoices.Save(ctx, invoice) // allowed: the loop is the callback's
}

// Split invoices an order's lines and, for a whole split, saves the order.
func (a *Application) Split(ctx context.Context, id string, whole bool) error {
	order, err := a.orders.Get(ctx, id)
	if err != nil {
		return err
	}
	return a.tx.Within(ctx, func(ctx context.Context) error {
		if whole {
			if err := a.splitOrder(ctx, order); err != nil {
				return err
			}
			return a.orders.Save(ctx, order) // want `a second Repository write runs on the same path of the transaction`
		}
		return a.splitLines(ctx, order)
	})
}

func (a *Application) splitOrder(ctx context.Context, order *domain.Order) error {
	if len(order.Lines) == 0 {
		return nil
	}
	return a.splitLines(ctx, order)
}

func (a *Application) splitLines(ctx context.Context, order *domain.Order) error {
	rest := &domain.Order{ID: order.ID, Lines: order.Lines[1:]}
	if err := a.splitOrder(ctx, rest); err != nil {
		return err
	}
	return a.invoices.Save(ctx, domain.NewInvoice(order.Lines[0]))
}

type localSaver interface {
	save(ctx context.Context, order *domain.Order) error
}

type orderLocalSaver struct {
	orders domain.Repository
}

func (s orderLocalSaver) save(ctx context.Context, order *domain.Order) error {
	return s.orders.Save(ctx, order)
}

// PayThroughIndirectCallback saves twice through a local callback variable and an unexported local interface.
func (a *Application) PayThroughIndirectCallback(ctx context.Context, id string) error {
	order, err := a.orders.Get(ctx, id)
	if err != nil {
		return err
	}
	var saver localSaver = orderLocalSaver{orders: a.orders}
	cb := func(ctx context.Context) error {
		if err := saver.save(ctx, order); err != nil {
			return err
		}
		return a.orders.Save(ctx, order) // want `a second Repository write runs on the same path of the transaction`
	}
	return a.tx.Within(ctx, cb)
}

// PayThroughCrossPackageHelper saves twice across a cross-package helper and a direct Save.
func (a *Application) PayThroughCrossPackageHelper(ctx context.Context, id string) error {
	order, err := a.orders.Get(ctx, id)
	if err != nil {
		return err
	}
	return a.tx.Within(ctx, func(ctx context.Context) error {
		if err := persistence.SaveOrder(ctx, a.orders, order); err != nil {
			return err
		}
		return a.orders.Save(ctx, order) // want `a second Repository write runs on the same path of the transaction`
	})
}
