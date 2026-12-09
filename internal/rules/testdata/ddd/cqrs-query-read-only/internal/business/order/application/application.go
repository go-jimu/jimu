package application

import (
	"github.com/go-jimu/components/transaction"

	"example.com/svc/internal/business/order/domain"
)

// Application runs the order use cases.
type Application struct {
	tx     transaction.Transactor // allowed
	orders domain.Repository      // allowed
}
