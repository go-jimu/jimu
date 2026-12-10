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

// OrderRepriced is a Domain Event whose payload sits behind named slice, map, array and generic types.
type OrderRepriced struct {
	Lines   LineList           `json:"lines"`   // allowed
	Entries EntriesByID        `json:"entries"` // allowed
	Corners Corners            `json:"corners"` // allowed
	Items   Page[RepricedItem] `json:"items"`   // allowed
	Fees    Page[Fee]          `json:"fees"`    // allowed
	Audit   Audit              `json:"-"`       // allowed: JSON skips the field
	Hidden  struct {
		Ref string // allowed: JSON skips the field holding it
	} `json:"-"`
	draft Draft
	Price Price `json:"price"` // allowed
}

// Kind names the event.
func (OrderRepriced) Kind() event.Kind { return "order.repriced" }

// LineList is a named slice of payload structs.
type LineList []Line

// Line is reached through LineList.
type Line struct {
	SKU string // want `event payload Line\.SKU has an implicit json name`
}

// EntriesByID is a named map of payload structs.
type EntriesByID map[string]Entry

// Entry is reached through EntriesByID.
type Entry struct {
	Note string // want `event payload Entry\.Note has an implicit json name`
}

// Corners is a named array of payload structs.
type Corners [2]Point

// Point is reached through Corners.
type Point struct {
	X int // want `event payload Point\.X has an implicit json name`
}

// Page is a generic payload wrapper.
type Page[T any] struct {
	Data []T `json:"data"` // allowed
}

// RepricedItem is reached through Page[RepricedItem].
type RepricedItem struct {
	Qty int // want `event payload RepricedItem\.Qty has an implicit json name`
}

// Fee is reached through Page[Fee], a second instantiation of Page.
type Fee struct {
	Cents int // want `event payload Fee\.Cents has an implicit json name`
}

// Audit is held only by a field JSON skips.
type Audit struct {
	By string // allowed: outside the JSON payload
}

// Draft is held only by an unexported field.
type Draft struct {
	Body string // allowed: outside the JSON payload
}

// Price shapes its own JSON through MarshalJSON.
type Price struct {
	Amount   int64    // allowed: MarshalJSON decides the JSON shape
	Currency Currency `json:"currency"` // allowed: json tags may still shape what MarshalJSON writes
}

// Currency is reached only through Price, whose MarshalJSON decides whether it is written.
type Currency struct {
	Code string // allowed: beyond a MarshalJSON, tags are optional
}

// MarshalJSON writes the price as a string.
func (p Price) MarshalJSON() ([]byte, error) { return []byte(`"0"`), nil }

// Confirmation declares the fields OrderAccepted carries.
type Confirmation struct {
	OrderID string `json:"order_id"` // allowed
	Signer  string // want `event payload Confirmation\.Signer has an implicit json name`
}

// OrderAccepted is a Domain Event declared from Confirmation.
type OrderAccepted Confirmation

// Kind names the event.
func (OrderAccepted) Kind() event.Kind { return "order.accepted" }
