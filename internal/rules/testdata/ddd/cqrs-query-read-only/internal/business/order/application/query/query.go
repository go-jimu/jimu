package query

import (
	"github.com/go-jimu/components/event"
	"github.com/go-jimu/components/idempotency"
	"github.com/go-jimu/components/message/inbox"
	"github.com/go-jimu/components/task"
	"github.com/go-jimu/components/transaction"

	"example.com/svc/internal/business/order/domain"
)

// Repository reads order views.
type Repository interface {
	List() ([]string, error)
}

// Orders answers order queries.
type Orders struct {
	reads      Repository             // allowed
	tx         transaction.Transactor // want `internal/business/order/application/query uses transaction\.Transactor\. The query service holds write-side machinery`
	dispatcher event.Dispatcher       // want `uses event\.Dispatcher`
	guard      *idempotency.Guard     // want `uses idempotency\.Guard`
	orders     domain.Repository      // want `uses domain\.Repository`
	tasks      task.Enqueuer          // want `uses task\.Enqueuer`
	messages   *inbox.Inbox           // want `uses inbox\.Inbox`
}
