// Package infrastructure adapts the Ports of the order context.
package infrastructure

import (
	"context"

	"github.com/go-jimu/components/event"

	"example.com/svc/internal/business/order/application"
	"example.com/svc/internal/business/order/domain"
)

// Warehouse calls the warehouse; its method has the shape a typed Bind takes.
type Warehouse struct{}

// NewWarehouse creates the adapter.
func NewWarehouse() *Warehouse { return &Warehouse{} }

// NewWarehouseNotifier creates the adapter as the Port it implements.
func NewWarehouseNotifier() application.WarehouseNotifier { return &Warehouse{} }

// NotifyPlaced tells the warehouse of a placed order.
func (w *Warehouse) NotifyPlaced(ctx context.Context, placed domain.OrderPlaced) error { return nil }

// Projector implements event.Handler, so it is a handler wherever it is declared.
type Projector struct{}

// NewProjector creates the handler.
func NewProjector() *Projector { return &Projector{} }

// Listening names the events Projector handles.
func (p *Projector) Listening() []event.Kind { return nil }

// Handle handles the event.
func (p *Projector) Handle(ctx context.Context, e event.Event) {}
