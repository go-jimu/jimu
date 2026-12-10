// Package consumer handles the messages and tasks of the order context.
package consumer

import (
	"context"

	"github.com/go-jimu/components/message"
	"github.com/go-jimu/components/task"
)

// Paid is a payload.
type Paid struct{}

// Payments handles payment messages.
type Payments struct{}

// NewPayments creates the handler.
func NewPayments() *Payments { return &Payments{} }

// Handle handles one message.
func (h *Payments) Handle(ctx context.Context, msg message.Message, paid *Paid) error { return nil }

// Refunds handles refund messages.
type Refunds struct{}

// NewRefunds creates the handler.
func NewRefunds() *Refunds { return &Refunds{} }

// Handle handles one message.
func (h *Refunds) Handle(ctx context.Context, msg message.Message, paid *Paid) error { return nil }

// Reminders handles reminder tasks.
type Reminders struct{}

// NewReminders creates the handler.
func NewReminders() *Reminders { return &Reminders{} }

// Handle handles one task.
func (h *Reminders) Handle(ctx context.Context, t task.Task, paid *Paid) error { return nil }

// Expiries handles expiry tasks.
type Expiries struct{}

// NewExpiries creates the handler.
func NewExpiries() *Expiries { return &Expiries{} }

// Handle handles one task.
func (h *Expiries) Handle(ctx context.Context, t task.Task, paid *Paid) error { return nil }
