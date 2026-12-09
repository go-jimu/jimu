// Package messagehandler consumes Integration Messages.
package messagehandler

import (
	"context"

	orderintegrationv1 "example.com/svc/gen/order/integration/v1"
	"example.com/svc/gen/user/integration/v1"
	"github.com/go-jimu/components/message"
)

// Handler consumes messages.
type Handler struct{}

// Handle consumes UserRegisteredV1.
func (*Handler) Handle(ctx context.Context, msg message.Message, payload *userintegrationv1.UserRegisteredV1) error { // allowed
	return nil
}

// HandleShipped consumes OrderShippedV1.
func (*Handler) HandleShipped(_ context.Context, _ message.Message, p *orderintegrationv1.OrderShippedV1) error { // want "message handler HandleShipped consumes order.integration.v1.OrderShippedV1, which kafka.topics in configs/server/defaults.yml lacks"
	return nil
}
