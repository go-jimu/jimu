package clock_test

import (
	"testing"

	"example.com/svc/internal/pkg/ticker"
)

func TestTick(t *testing.T) { _ = ticker.Tick() }
