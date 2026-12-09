// Package ordertest runs the order use cases on an in-memory transaction driver.
package ordertest

import "github.com/go-jimu/components/transaction"

// Transactions holds the manager a test opens transactions on.
type Transactions struct {
	Manager *transaction.Manager // allowed: a test support package builds the runtime the use cases run on
}
