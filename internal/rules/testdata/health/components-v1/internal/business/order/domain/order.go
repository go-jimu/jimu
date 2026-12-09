// Package domain holds the order model.
package domain

import "github.com/go-jimu/components/transaction"

// Store saves orders in a transaction; components runtime in domain is unreported below v1.
type Store struct {
	Tx transaction.Transactor
}

// Kind names an event in the layout components had before v1.
type Kind string

// OrderPlaced is a Domain Event; its json tags are unreported below v1, where jimu cannot tell an event from another domain type.
type OrderPlaced struct {
	OrderID string `json:"order_id"`
}

// Kind names the event.
func (OrderPlaced) Kind() Kind { return "order.placed" }
