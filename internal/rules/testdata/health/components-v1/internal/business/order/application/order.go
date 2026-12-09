// Package application holds the order use cases.
package application

import "github.com/go-jimu/components/transaction"

// Application runs the order use cases.
type Application struct {
	Manager *transaction.Manager
}
