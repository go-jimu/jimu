package ticker

import "example.com/svc/internal/jimu/clock"

// Tick reads the clock.
func Tick() int { return clock.Now() }
