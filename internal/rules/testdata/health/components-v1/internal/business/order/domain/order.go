// Package domain holds the order model.
package domain

import "github.com/go-jimu/components/transaction"

// Store saves orders in a transaction; components runtime in domain is unreported below v1.
type Store struct {
	Tx transaction.Transactor
}
