// Package infrastructure adapts providers for the order context.
package infrastructure

import (
	"time"

	"example.com/svc/internal/pkg/clock"
	_ "example.com/svc/internal/pkg/httpx" // allowed: infrastructure may use net/http
)

type fixed struct{}

func (fixed) Now() time.Time { return time.Time{} }

// NewClock returns the clock of the order context.
func NewClock() clock.Clock { return fixed{} } // want `internal/business/order/infrastructure returns clock.Clock from NewClock, an interface of internal/pkg`
