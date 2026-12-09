// Package domain is the order model.
package domain

import "github.com/go-jimu/components/event"

// OrderPaid records a payment.
type OrderPaid struct {
	OrderID string `json:"order_id"`
}

// Kind names the event.
func (OrderPaid) Kind() event.Kind { return "order.paid" }

// Validate checks the event.
func (e OrderPaid) Validate() error { return nil } // allowed

// OrderShipped records a shipment.
type OrderShipped struct {
	OrderID string `json:"order_id"`
}

// Kind names the event.
func (OrderShipped) Kind() event.Kind { return "order.shipped" }

// Validate checks the event.
func (e *OrderShipped) Validate() error { return nil } // want `event domain.OrderShipped implements Validate on a pointer receiver`
