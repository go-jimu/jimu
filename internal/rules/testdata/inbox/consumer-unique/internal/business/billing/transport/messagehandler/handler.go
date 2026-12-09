package messagehandler

import (
	"github.com/go-jimu/components/message"
	"github.com/go-jimu/components/message/inbox"
)

// Middleware deduplicates messages.
func Middleware(messages *inbox.Inbox) message.Middleware {
	return messages.Middleware("notification.welcome") // global `internal/business/billing/transport/messagehandler registers inbox consumer name "notification.welcome", also registered at internal/business/notification/transport/messagehandler/handler.go:\d+`
}
