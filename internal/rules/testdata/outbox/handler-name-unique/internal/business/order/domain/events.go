package domain

import "github.com/go-jimu/components/event"

// OrderPlaced is a Domain Event.
type OrderPlaced struct {
	OrderID string `json:"order_id"`
}

// Kind names the event.
func (OrderPlaced) Kind() event.Kind { return "order.placed" }
