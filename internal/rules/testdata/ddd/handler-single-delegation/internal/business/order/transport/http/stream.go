// Package http streams order updates.
package http

import (
	"context"

	"example.com/svc/internal/business/order/application"
)

// Stream serves the update stream.
type Stream struct {
	app *application.Application
}

// Watch delegates once and drains the subscription that use case returned.
func (s *Stream) Watch(ctx context.Context, id string, send func(string)) error {
	sub, err := s.app.Watch(ctx, id) // allowed
	if err != nil {
		return err
	}
	defer sub.Close() // allowed: Close belongs to the Watch call
	for {
		update, err := sub.Next(ctx) // allowed: Next belongs to the Watch call
		if err != nil {
			return err
		}
		send(update)
	}
}

// WatchAndPay starts a second use case beside the subscription.
func (s *Stream) WatchAndPay(ctx context.Context, id string) error {
	sub, err := s.app.Watch(ctx, id)
	if err != nil {
		return err
	}
	defer sub.Close()
	return s.app.Pay(ctx, id) // want `WatchAndPay calls a second use case on one path, application.Application.Pay`
}
