package application

import "github.com/go-jimu/components/transaction"

// Application runs the order use cases.
type Application struct {
	tx      transaction.Transactor // allowed
	manager *transaction.Manager   // want `internal/business/order/application uses transaction\.Manager\. Application depends on the transaction\.Transactor port`
}
