package ticker

import "example.com/svc/internal/pkg/runtime/clock"

// Tick reads the clock.
func Tick() int { return clock.Now() }
