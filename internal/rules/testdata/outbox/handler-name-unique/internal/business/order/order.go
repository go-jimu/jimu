package order

import (
	"context"
	"fmt"

	"github.com/go-jimu/components/event/outbox"

	"example.com/svc/internal/business/order/application/eventhandler"
	"example.com/svc/internal/business/order/domain"
)

func bind(relay *outbox.Outbox, counts *eventhandler.Counts, shard int) error {
	if err := outbox.Bind(relay, counts.Name(), counts.Handle); err != nil { // global `internal/business/order registers outbox handler name "order.count-placed", also registered at internal/business/billing/billing.go:\d+\. Two handlers with one name`
		return err
	}
	_, err := outbox.NewHandler("order.audit", func(ctx context.Context, e domain.OrderPlaced) error { return nil }) // allowed
	if err != nil {
		return err
	}
	return outbox.Bind(relay, fmt.Sprintf("order.shard-%d", shard), counts.Handle) // want `internal/business/order passes a computed outbox handler name to outbox\.Bind\. The outbox keys every pending delivery by handler name`
}

const (
	refundName  = "order.refund-placed"
	restockName = "order.restock-placed"
)

func bindNamed(relay *outbox.Outbox, counts *eventhandler.Counts) error {
	name := refundName
	if err := outbox.Bind(relay, name, counts.Handle); err != nil { // allowed: a variable assigned once from a constant
		return err
	}
	if err := bindLogged(relay, restockName, counts); err != nil { // allowed: the wrapper forwards the constant
		return err
	}
	return bindLogged(relay, fmt.Sprintf("order.%s", name), counts) // want `internal/business/order passes a computed outbox handler name to outbox\.Bind`
}

func bindLogged(relay *outbox.Outbox, name string, counts *eventhandler.Counts) error {
	return outbox.Bind(relay, name, counts.Handle) // allowed: the callers of bindLogged name the handler
}
