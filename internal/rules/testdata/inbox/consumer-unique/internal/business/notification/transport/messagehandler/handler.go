package messagehandler

import (
	"context"

	"github.com/go-jimu/components/message"
	"github.com/go-jimu/components/message/inbox"
)

const welcomeConsumer = "notification.welcome"

// Handle handles one message.
func Handle(ctx context.Context, messages *inbox.Inbox, id, consumer string) error {
	if _, err := messages.Within(ctx, welcomeConsumer, id, func(context.Context) error { return nil }); err != nil { // global `registers inbox consumer name "notification.welcome", also registered at internal/business/billing/transport/messagehandler/handler.go:\d+`
		return err
	}
	if _, err := messages.JoinTx(ctx, "notification.audit", id, func(context.Context) error { return nil }); err != nil { // allowed
		return err
	}
	_, err := messages.Within(ctx, consumer, id, func(context.Context) error { return nil }) // want `internal/business/notification/transport/messagehandler passes a computed inbox consumer name to inbox\.Inbox\.Within\. The inbox records processed messages per consumer name`
	return err
}

// Middleware deduplicates billing messages.
func Middleware(messages *inbox.Inbox) message.Middleware {
	return messages.Middleware("notification.billing") // allowed
}
