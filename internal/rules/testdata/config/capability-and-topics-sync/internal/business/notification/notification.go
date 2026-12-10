// Package notification wires the notification context.
package notification

import (
	"context"

	orderintegrationv1 "example.com/svc/gen/order/integration/v1"
	"example.com/svc/internal/business/notification/infrastructure/storage"
	"example.com/svc/internal/business/notification/transport/messagehandler"
	"github.com/go-jimu/components/message"
)

// StorageConfig is the storage section the entry reads.
type StorageConfig = storage.Config

const registeredKind = "user.integration.v1.UserRegisteredV1"

// Bind subscribes the notification handlers.
func Bind(registry *message.PayloadRegistry, subscriber message.Subscriber, handler *messagehandler.Handler, kind string) error {
	if err := message.Bind(registry, subscriber, handler.Handle); err != nil { // allowed
		return err
	}
	if err := message.Bind(registry, subscriber, func(ctx context.Context, _ message.Message, p *orderintegrationv1.OrderShippedV1) error { // want "message.Bind binds a func literal to order.integration.v1.OrderShippedV1, which kafka.topics in configs/server/defaults.yml lacks"
		return handler.Ship(ctx, p)
	}); err != nil {
		return err
	}
	if err := message.Bind(registry, subscriber, handler.HandleShipped, message.WithKind("order.integration.v1.OrderShipped")); err != nil { // want "message.Bind binds handler.HandleShipped to order.integration.v1.OrderShipped, which kafka.topics"
		return err
	}
	if err := message.Bind(registry, subscriber, handler.HandleShipped, message.WithKind(registeredKind)); err != nil { // allowed: the WithKind constant is listed
		return err
	}
	return message.Bind(registry, subscriber, handler.HandleShipped, message.WithKind(message.Kind(kind))) // allowed: a kind computed at runtime is out of reach
}
