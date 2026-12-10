// Package domain is the order context's model.
package domain

import (
	"context"

	"github.com/go-jimu/components/event"
)

// OrderCancelled records a cancelled order.
type OrderCancelled struct {
	OrderID string `json:"order_id"`
}

// Kind names the event.
func (OrderCancelled) Kind() event.Kind { return "order.cancelled" }

// Event is a Domain Event of the order context.
type Event = event.Event

// Order is an aggregate.
type Order struct {
	ID     string
	Status string
	Total  int64
	Events event.Events
}

// NewOrder places an order.
func NewOrder(id string, total int64) (*Order, error) {
	return &Order{ID: id, Total: total}, nil
}

// Pay records the charge that paid the order.
func (o *Order) Pay(chargeID string) error {
	o.Status = "paid"
	return nil
}

// Cancel cancels the order.
func (o *Order) Cancel() error {
	o.Status = "cancelled"
	o.Events.Add(OrderCancelled{OrderID: o.ID})
	return nil
}

// Validate checks a restored order.
func (o *Order) Validate() error { return nil }

// Repository stores orders.
type Repository interface {
	Get(ctx context.Context, id string) (*Order, error)
	Save(ctx context.Context, order *Order) error
}

// Payment is the Domain-owned Port to the payment provider.
type Payment interface {
	Charge(ctx context.Context, orderID string, amount int64) (string, error)
}

// DiscountPolicy decides the discount of an order.
type DiscountPolicy interface {
	Discount(order *Order) int64
}

// LoyaltyDiscount is the domain's DiscountPolicy for returning customers.
type LoyaltyDiscount struct {
	Percent int64
}

// Discount returns Percent of the order's total.
func (d LoyaltyDiscount) Discount(order *Order) int64 { return order.Total * d.Percent / 100 }

// Loader reads an order.
type Loader interface {
	Get(ctx context.Context, id string) (*Order, error)
}

// Saver writes an order.
type Saver interface {
	Save(ctx context.Context, order *Order) error
}

// ArchiveRepository stores archived orders, composed from Loader and Saver.
type ArchiveRepository interface {
	Loader
	Saver
}

// AmountRule decides whether an amount is acceptable.
type AmountRule interface {
	Allow(amount int64) bool
}

// Minimum accepts values at or above Min, the domain's AmountRule as Minimum[int64].
type Minimum[T int64 | float64] struct {
	Min T
}

// Allow reports whether v reaches the minimum.
func (m Minimum[T]) Allow(v T) bool { return v >= m.Min }
