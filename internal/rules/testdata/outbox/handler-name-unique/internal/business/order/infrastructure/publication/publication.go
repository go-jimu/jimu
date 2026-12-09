package publication

import (
	"context"

	"github.com/go-jimu/components/event/outbox"
	"github.com/go-jimu/components/event/outbox/publish"
	"github.com/go-jimu/components/message"

	"example.com/svc/internal/business/order/domain"
)

// OrderPlacedHandler names the publication.
const OrderPlacedHandler = "order.publish-order-placed"

// Bind registers the publications.
func Bind(relay *outbox.Outbox, pub message.Publisher) error {
	return publish.Bind(relay, OrderPlacedHandler, pub, func(ctx context.Context, e domain.OrderPlaced) (publish.Outgoing, error) { // allowed
		return publish.Outgoing{}, nil
	})
}
