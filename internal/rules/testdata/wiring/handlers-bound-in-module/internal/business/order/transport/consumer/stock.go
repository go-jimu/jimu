package consumer

import (
	"context"

	"github.com/go-jimu/components/message"
)

// Moved is a payload.
type Moved struct{}

// Arrivals handles arrival messages.
type Arrivals struct{}

// NewArrivals creates the handler.
func NewArrivals() *Arrivals { return &Arrivals{} }

// Handle handles one message.
func (h *Arrivals) Handle(ctx context.Context, msg message.Message, moved *Moved) error { return nil }

// Returns handles return messages.
type Returns struct{}

// NewReturns creates the handler.
func NewReturns() *Returns { return &Returns{} }

// Handle handles one message.
func (h *Returns) Handle(ctx context.Context, msg message.Message, moved *Moved) error { return nil }

// Losses handles loss messages.
type Losses struct{}

// NewLosses creates the handler.
func NewLosses() *Losses { return &Losses{} }

// Handle handles one message.
func (h *Losses) Handle(ctx context.Context, msg message.Message, moved *Moved) error { return nil }

// Counts handles count messages.
type Counts struct{}

// Handle handles one message.
func (h *Counts) Handle(ctx context.Context, msg message.Message, moved *Moved) error { return nil }
