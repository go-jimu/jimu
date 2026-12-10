// Package application holds the order use cases.
package application

import (
	"context"

	"github.com/go-jimu/components/event"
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

// Events dispatches Domain Events.
type Events interface { // want `Events restates event.Dispatcher`
	DispatchAll(ctx context.Context, events []event.Event) error
}

// Transactions joins the Transactor and the Dispatcher.
type Transactions interface { // want `Transactions restates event.Dispatcher and transaction.Transactor\. .* Depend on event.Dispatcher and transaction.Transactor directly and delete Transactions`
	Within(ctx context.Context, fn func(context.Context) error) error
	Dispatch(ctx context.Context, e event.Event) error
}

// Ledger adds a method of its own to the Transactor's.
type Ledger interface { // want `Ledger restates transaction.Transactor\. .* leave Ledger the methods that are its own`
	Within(ctx context.Context, fn func(context.Context) error) error
	Balance(ctx context.Context, account string) (int64, error)
}

// Announcer takes its events another way.
type Announcer interface { // allowed: the variadic method is no method of event.Dispatcher
	Dispatch(ctx context.Context, events ...event.Event) error
}

// Locker runs work under a lock and releases it.
type Locker interface { // allowed: an interface of several methods restates a contract by a method's name and signature alone
	Locked(ctx context.Context, fn func(ctx context.Context) error) error
	Release(ctx context.Context) error
}
