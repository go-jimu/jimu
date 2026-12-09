package connectrpc

import (
	"github.com/go-jimu/components/transaction"

	"example.com/svc/internal/business/order/application"
	"example.com/svc/internal/business/order/domain"
)

// Handler serves the order API.
type Handler struct {
	app    *application.Application // allowed
	orders domain.OrderRepository   // want `internal/business/order/transport/connectrpc uses domain\.OrderRepository\. The handler orchestrates repositories or transactions`
	tx     transaction.Transactor   // want `uses transaction\.Transactor`
}
