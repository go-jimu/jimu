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

// UnitOfWork names the callback's context.
type UnitOfWork interface { // want `UnitOfWork restates transaction.Transactor`
	Within(ctx context.Context, fn func(ctx context.Context) error) error
}

// Retrier runs work with another callback shape.
type Retrier interface { // allowed: the callback returns a result besides the error
	Within(ctx context.Context, fn func(ctx context.Context) (int, error)) error
}

// Atomic gives Within another name.
type Atomic interface { // want `Atomic restates transaction.Transactor, naming Within Atomically`
	Atomically(ctx context.Context, fn func(ctx context.Context) error) error
}
