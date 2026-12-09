package domain

import "github.com/go-jimu/components/event"

// OrderPlaced is a Domain Event.
type OrderPlaced struct {
	OrderID   string `json:"order_id"` // allowed
	Total     int64  `json:"total"`    // allowed
	Internal  string `json:"-"`        // allowed: excluded on purpose
	CreatedAt string // want `internal/business/order/domain event OrderPlaced\.CreatedAt has an implicit json name\. The JSON key follows the Go field name.*Tag the field json:"created_at"`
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
	Amount int64 // allowed: only events and the structs their fields reach need json tags
}

// OrderShipped is a Domain Event whose payload nests other structs.
type OrderShipped struct {
	OrderID string            `json:"order_id"` // allowed
	Items   []ShippedItem     `json:"items"`    // allowed
	Carrier *Carrier          `json:"carrier"`  // allowed
	Parcels map[string]Parcel `json:"parcels"`  // allowed
	Address struct {
		City string // want `event OrderShipped\.Address\.City has an implicit json name.*json:"city"`
	} `json:"address"`
}

// Kind names the event.
func (OrderShipped) Kind() event.Kind { return "order.shipped" }

// ShippedItem is a line of OrderShipped, reached through a slice.
type ShippedItem struct {
	SKU      string // want `event payload ShippedItem\.SKU has an implicit json name.*json:"sku"`
	Quantity int    `json:"quantity"` // allowed
}

// Carrier is reached through a pointer.
type Carrier struct {
	Name     string   `json:"Name"`     // want `event payload Carrier\.Name has json tag "Name"`
	Tracking Tracking `json:"tracking"` // allowed
}

// Tracking is reached through a nested struct field.
type Tracking struct {
	Code string // want `event payload Tracking\.Code has an implicit json name`
}

// Parcel is reached through a map value.
type Parcel struct {
	Weight int // want `event payload Parcel\.Weight has an implicit json name`
}
