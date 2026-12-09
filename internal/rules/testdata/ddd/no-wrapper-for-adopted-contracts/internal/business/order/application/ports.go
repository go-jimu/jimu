// Package application holds the order use cases.
package application

import (
	"context"

	"github.com/go-jimu/components/message"
	"github.com/go-jimu/components/task"
)

// Transactor runs work in a transaction.
type Transactor interface { // want `Transactor restates transaction.Transactor`
	Within(ctx context.Context, fn func(context.Context) error) error
}

// Publisher publishes messages.
type Publisher interface { // want `Publisher restates message.Publisher`
	Publish(context.Context, message.Message) error
}

// Scheduler enqueues tasks.
type Scheduler interface { // want `Scheduler restates task.Enqueuer`
	Enqueue(ctx context.Context, t task.Task, opts ...task.EnqueueOption) error
}

// Billing charges orders.
type Billing interface { // allowed
	Charge(ctx context.Context, orderID string) error
}
