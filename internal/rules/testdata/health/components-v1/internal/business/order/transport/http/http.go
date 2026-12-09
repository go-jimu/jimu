// Package http serves orders.
package http

import (
	"context"

	"github.com/go-jimu/components/transaction"
)

// Handler holds a Transactor; unreported below v1.
type Handler struct {
	Tx transaction.Transactor
}

// Unit restates Within; unreported below v1.
type Unit interface {
	Within(ctx context.Context, fn func(context.Context) error) error
}
