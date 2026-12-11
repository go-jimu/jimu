package clock_test

import (
	"testing"

	"example.com/svc/internal/jimu/ticker"
)

func TestTick(t *testing.T) { _ = ticker.Tick() }
