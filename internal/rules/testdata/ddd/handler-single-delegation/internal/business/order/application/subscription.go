package application

import "context"

// Subscription streams order updates.
type Subscription interface {
	Next(ctx context.Context) (string, error)
	Close() error
}

// Watch subscribes to the updates of an order.
func (a *Application) Watch(ctx context.Context, id string) (Subscription, error) { return nil, nil }
