package domain

import (
	"encoding/json"
	"strings"

	"github.com/go-jimu/components/event"
)

// Order is the aggregate.
type Order struct {
	ID     string `validate:"required"`               // allowed
	Status int    `xorm:"'status'"`                   // want `internal/business/order/domain field Order\.Status has a xorm tag\. The domain type carries a persistence.*Map the field in an infrastructure DO`
	Total  int64  `json:"total" yaml:"total"`         // want `field Order\.Total has a yaml tag` `field Order\.Total has a json tag.*Give the JSON shape`
	Notes  string `db:"notes" protobuf:"bytes,1,opt"` // want `field Order\.Notes has a db tag` `field Order\.Notes has a protobuf tag`
	Meta   struct {
		Source string `db:"source"` // want `field Order\.Meta\.Source has a db tag`
	}
}

// OrderPlaced is a Domain Event.
type OrderPlaced struct {
	OrderID string `json:"order_id"` // allowed: events carry json tags
}

// Kind names the event.
func (OrderPlaced) Kind() event.Kind { return "order.placed" }

// OrderShipped is a Domain Event whose payload nests other structs.
type OrderShipped struct {
	OrderID string        `json:"order_id"` // allowed
	Items   []ShippedItem `json:"items"`    // allowed
	Address struct {
		City string `json:"city"` // allowed: an anonymous struct inside an event
	} `json:"address"`
}

// Kind names the event.
func (*OrderShipped) Kind() event.Kind { return "order.shipped" }

// ShippedItem is part of the OrderShipped payload.
type ShippedItem struct {
	SKU    string  `json:"sku"`    // allowed: an event payload type
	Weight *Weight `json:"weight"` // allowed
}

// Weight is reached from ShippedItem through a pointer.
type Weight struct {
	Grams int `json:"grams"` // allowed: an event payload type
}

// Address is a value object outside any event.
type Address struct {
	City string `json:"city"` // want `field Address\.City has a json tag`
}

// OrderRepriced is a Domain Event whose payload sits behind a named slice.
type OrderRepriced struct {
	Lines LineList `json:"lines"` // allowed
	Audit Audit    `json:"-"`     // allowed
	draft Draft
}

// Kind names the event.
func (OrderRepriced) Kind() event.Kind { return "order.repriced" }

// LineList is a named slice of payload structs.
type LineList []Line

// Line is reached through LineList.
type Line struct {
	SKU string `json:"sku"` // allowed: an event payload type
}

// Audit is held only by a field JSON skips.
type Audit struct {
	By string `json:"by"` // want `field Audit\.By has a json tag`
}

// Draft is held only by an unexported field.
type Draft struct {
	Body string `json:"body"` // want `field Draft\.Body has a json tag`
}

// OrderRouted is a Domain Event naming the channel it was routed through.
type OrderRouted struct {
	OrderID string  `json:"order_id"` // allowed
	Channel Channel `json:"channel"`  // allowed
}

// Kind names the event.
func (OrderRouted) Kind() event.Kind { return "order.routed" }

// Channel encodes its own fields through a plain copy of itself.
type Channel struct {
	Name string `json:"name"` // allowed: its MarshalJSON encodes these fields into the event
	Hops []Hop  `json:"hops"` // allowed
}

// MarshalJSON lower-cases the name before the plain encoding.
func (c Channel) MarshalJSON() ([]byte, error) {
	type plain Channel
	c.Name = strings.ToLower(c.Name)
	return json.Marshal(plain(c))
}

// Hop is reached from an event through Channel.
type Hop struct {
	Via string `json:"via"` // allowed: an event payload type beyond a MarshalJSON
}

// Confirmation declares the fields two events share.
type Confirmation struct {
	OrderID string `json:"order_id"` // allowed: OrderAccepted is declared from this type
	By      Signer `json:"by"`       // allowed
}

// Signer is reached from an event through the type it is declared from.
type Signer struct {
	Name string `json:"name"` // allowed: an event payload type
}

// OrderAccepted is a Domain Event declared from Confirmation.
type OrderAccepted Confirmation

// Kind names the event.
func (OrderAccepted) Kind() event.Kind { return "order.accepted" }
