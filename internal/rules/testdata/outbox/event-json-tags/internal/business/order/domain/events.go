package domain

import "github.com/go-jimu/components/event"

// OrderPlaced is a Domain Event.
type OrderPlaced struct {
	OrderID   string `json:"order_id"` // allowed
	Total     int64  `json:"total"`    // allowed
	Internal  string `json:"-"`        // allowed: excluded on purpose
	CreatedAt string // want `internal/business/order/domain event OrderPlaced\.CreatedAt has an implicit json name\. Event fields carry explicit snake_case json tags.*Tag the field json:"created_at"`
	Customer  string `json:"customerID"` // want `event OrderPlaced\.Customer has json tag "customerID"`
	note      string
}

// Kind names the event.
func (OrderPlaced) Kind() event.Kind { return "order.placed" }

// OrderCancelled is a Domain Event with a pointer receiver.
type OrderCancelled struct {
	Reason string // want `event OrderCancelled\.Reason has an implicit json name`
}

// Kind names the event.
func (*OrderCancelled) Kind() event.Kind { return "order.cancelled" }

// Money is a value object, not an event.
type Money struct {
	Amount int64 // allowed: only events need json tags
}
