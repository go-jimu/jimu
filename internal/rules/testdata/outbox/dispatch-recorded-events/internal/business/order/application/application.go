package application

import (
	"context"

	"github.com/go-jimu/components/event"
	"github.com/go-jimu/components/event/outbox"
	"github.com/go-jimu/components/transaction"

	"example.com/svc/internal/business/order/domain"
)

var _ = outbox.MarkDone

// Application runs order use cases.
type Application struct {
	tx         transaction.Transactor
	orders     domain.Repository
	invoices   domain.InvoiceRepository
	dispatcher event.Dispatcher
}

// Place saves and dispatches the recorded event.
func (a *Application) Place(ctx context.Context, id string) error {
	order, err := domain.NewOrder(id)
	if err != nil {
		return err
	}
	return a.tx.Within(ctx, func(ctx context.Context) error {
		if err := a.orders.Save(ctx, order); err != nil { // allowed
			return err
		}
		return a.dispatcher.DispatchAll(ctx, order.Events.Drain())
	})
}

// Rename updates an order without recording any event.
func (a *Application) Rename(ctx context.Context, id, name string) error {
	order, err := a.orders.Get(ctx, id)
	if err != nil {
		return err
	}
	order.Rename(name)
	return a.tx.Within(ctx, func(ctx context.Context) error {
		return a.orders.Save(ctx, order) // allowed: Rename records no events
	})
}

// PlaceDropped saves an order whose constructor recorded an event without dispatching it.
func (a *Application) PlaceDropped(ctx context.Context, id string) error {
	order, err := domain.NewOrder(id)
	if err != nil {
		return err
	}
	return a.tx.Within(ctx, func(ctx context.Context) error {
		return a.orders.Save(ctx, order) // want `domain.Order is handed to Save after recording Domain Events without dispatching them`
	})
}

// PlaceReturningEvents saves an order and hands its drained events back to its caller.
func (a *Application) PlaceReturningEvents(ctx context.Context, id string) ([]event.Event, error) {
	order, err := domain.NewOrder(id)
	if err != nil {
		return nil, err
	}
	if err := a.orders.Save(ctx, order); err != nil { // allowed: caller receives the drained events
		return nil, err
	}
	return order.Events.Drain(), nil
}

// CreateReturningOrder saves a new order and returns it with its events still recorded.
func (a *Application) CreateReturningOrder(ctx context.Context, id string) (*domain.Order, error) {
	order, err := domain.NewOrder(id)
	if err != nil {
		return nil, err
	}
	if err := a.orders.Save(ctx, order); err != nil { // want `domain.Order is handed to Save after recording Domain Events without dispatching them`
		return nil, err
	}
	return order, nil
}

// PayDropped saves an order after a method recorded an event on it.
func (a *Application) PayDropped(ctx context.Context, id string) error {
	order, err := a.orders.Get(ctx, id)
	if err != nil {
		return err
	}
	order.Pay()
	return a.tx.Within(ctx, func(ctx context.Context) error {
		return a.orders.Save(ctx, order) // want `domain.Order is handed to Save after recording Domain Events without dispatching them`
	})
}

// CancelDropped removes an order after a method recorded an event on it.
func (a *Application) CancelDropped(ctx context.Context, id string) error {
	order, err := a.orders.Get(ctx, id)
	if err != nil {
		return err
	}
	order.Pay()
	return a.tx.Within(ctx, func(ctx context.Context) error {
		return a.orders.Remove(ctx, order) // want `domain.Order is handed to Remove after recording Domain Events without dispatching them`
	})
}

// PlaceDrainingAnother saves a new order and dispatches the events of another one.
func (a *Application) PlaceDrainingAnother(ctx context.Context, id, other string) error {
	order, err := domain.NewOrder(id)
	if err != nil {
		return err
	}
	previous, err := a.orders.Get(ctx, other)
	if err != nil {
		return err
	}
	return a.tx.Within(ctx, func(ctx context.Context) error {
		if err := a.orders.Save(ctx, order); err != nil { // want `domain.Order is handed to Save after recording Domain Events without dispatching them`
			return err
		}
		return a.dispatcher.DispatchAll(ctx, previous.Events.Drain())
	})
}

// RenameBesidePlaced saves a renamed order while another order holds the recorded events.
func (a *Application) RenameBesidePlaced(ctx context.Context, id, name string) (*domain.Order, error) {
	placed, err := domain.NewOrder(id)
	if err != nil {
		return nil, err
	}
	order, err := a.orders.Get(ctx, id)
	if err != nil {
		return nil, err
	}
	order.Rename(name)
	if err := a.orders.Save(ctx, order); err != nil { // allowed: the events were recorded on another order
		return nil, err
	}
	return placed, nil
}

// Bill saves an invoice and dispatches the events its event.Collection holds.
func (a *Application) Bill(ctx context.Context, id string) error {
	invoice, err := domain.NewInvoice(id)
	if err != nil {
		return err
	}
	return a.tx.Within(ctx, func(ctx context.Context) error {
		if err := a.invoices.Save(ctx, invoice); err != nil { // allowed
			return err
		}
		return a.dispatcher.DispatchAll(ctx, invoice.Events.Drain())
	})
}

// BillDropped saves an invoice and leaves the events of its event.Collection recorded.
func (a *Application) BillDropped(ctx context.Context, id string) error {
	invoice, err := domain.NewInvoice(id)
	if err != nil {
		return err
	}
	return a.tx.Within(ctx, func(ctx context.Context) error {
		return a.invoices.Save(ctx, invoice) // want `domain.Invoice is handed to Save after recording Domain Events without dispatching them`
	})
}

// PlaceReturningOtherEvents saves a placed order and returns events it built itself.
func (a *Application) PlaceReturningOtherEvents(ctx context.Context, id string) ([]event.Event, error) {
	order, err := domain.NewOrder(id)
	if err != nil {
		return nil, err
	}
	if err := a.orders.Save(ctx, order); err != nil { // want `domain.Order is handed to Save after recording Domain Events without dispatching them`
		return nil, err
	}
	return []event.Event{domain.OrderPlaced{OrderID: id}}, nil
}

// BillThroughHelper hands the invoice's recorded events to a function that drains and dispatches them.
func (a *Application) BillThroughHelper(ctx context.Context, id string) error {
	invoice, err := domain.NewInvoice(id)
	if err != nil {
		return err
	}
	return a.tx.Within(ctx, func(ctx context.Context) error {
		if err := a.invoices.Save(ctx, invoice); err != nil { // allowed: the helper drains the invoice's events
			return err
		}
		return a.dispatchRecorded(ctx, invoice.Events)
	})
}

func (a *Application) dispatchRecorded(ctx context.Context, recorded event.Collection) error {
	return a.dispatcher.DispatchAll(ctx, recorded.Drain())
}
