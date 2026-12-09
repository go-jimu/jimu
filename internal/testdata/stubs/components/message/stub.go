// Package message is a stub for jimu lint fixtures.
package message

import "context"

// Stub keeps the package non-empty.
const Stub = 1

// Message is a stub message.
type Message struct{}

// Publisher publishes messages.
type Publisher interface {
	Publish(ctx context.Context, msgs ...Message) error
}

// HandleFunc handles a message.
type HandleFunc func(context.Context, Message) error

// Middleware wraps a HandleFunc.
type Middleware func(next HandleFunc) HandleFunc
