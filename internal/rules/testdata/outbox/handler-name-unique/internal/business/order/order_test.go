package order

import (
	"testing"

	"github.com/go-jimu/components/event/outbox"

	"example.com/svc/internal/business/order/application/eventhandler"
)

func TestBind(t *testing.T) {
	counts := &eventhandler.Counts{}
	_ = outbox.Bind(&outbox.Outbox{}, "order.count-placed", counts.Handle) // allowed: tests bind handlers again
}
