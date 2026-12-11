package clock_test

import (
	"testing"

	"example.com/svc/internal/pkg/runtime/ticker"
)

func TestTick(t *testing.T) { _ = ticker.Tick() }
