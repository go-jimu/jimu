// Package publication publishes order events.
package publication

import (
	"time"

	"github.com/go-jimu/components/event/outbox"
	"github.com/go-jimu/components/event/outbox/publish"
	"github.com/go-jimu/components/message"

	"example.com/svc/internal/business/order/domain"
)

// Bind binds the translations.
func Bind(relay *outbox.Outbox, publisher message.Publisher) error {
	if err := publish.Bind(relay, "order.publish-placed", publisher, OrderPlaced); err != nil {
		return err
	}
	if err := publish.Bind(relay, "order.publish-placed-undated", publisher, func(placed domain.OrderPlaced) publish.Outgoing {
		return publish.Outgoing{ // want `the publish.Bind translator leaves Outgoing.OccurredAt unset\. Publishing fails the record on a zero OccurredAt.*Set OccurredAt from the time the event records`
			Payload: placed.OrderID,
			Key:     placed.OrderID,
		}
	}); err != nil {
		return err
	}
	return publish.Bind(relay, "order.publish-placed-now", publisher, func(placed domain.OrderPlaced) publish.Outgoing {
		return publish.Outgoing{ // want `the publish.Bind translator leaves Outgoing.Payload unset\. Publishing fails the record on a nil Payload`
			Key:        placed.OrderID,
			OccurredAt: time.Now(), // want `the publish.Bind translator calls time.Now\(\)`
		}
	})
}

// OrderPlaced translates the event.
func OrderPlaced(placed domain.OrderPlaced) publish.Outgoing {
	return publish.Outgoing{ // allowed
		Payload:    placed.OrderID,
		Key:        placed.OrderID,
		OccurredAt: time.Unix(0, 0),
	}
}
