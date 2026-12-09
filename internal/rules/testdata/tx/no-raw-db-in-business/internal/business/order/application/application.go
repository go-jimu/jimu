// Package application holds the order use cases.
package application

import "github.com/go-jimu/components/transaction"

// Application runs the order use cases in the transactor's transactions.
type Application struct {
	transactor transaction.Transactor // allowed: the Transactor opens the transaction the DB wrapper joins
}
