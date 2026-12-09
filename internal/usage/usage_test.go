package usage_test

import (
	"errors"
	"fmt"
	"testing"

	"github.com/go-jimu/jimu/internal/toolchain"
	"github.com/go-jimu/jimu/internal/usage"
)

func TestWrapMarksTheErrorAndKeepsItsMessage(t *testing.T) {
	cause := errors.New("pass a module path")
	err := fmt.Errorf("jimu new: %w", usage.Wrap(cause))
	if !errors.Is(err, usage.ErrUsage) || !errors.Is(err, cause) || err.Error() != "jimu new: pass a module path" {
		t.Errorf("err = %q, want a usage error wrapping its cause with the cause's message", err)
	}
	if usage.Wrap(nil) != nil {
		t.Error("Wrap(nil) is not nil")
	}
	if errors.Is(cause, usage.ErrUsage) {
		t.Error("an unmarked error is a usage error")
	}
}

func TestMissingAndOutdatedToolsAreUsageErrors(t *testing.T) {
	for _, err := range []error{toolchain.ErrMissing, toolchain.ErrOutdated} {
		if !errors.Is(fmt.Errorf("buf: %w", err), usage.ErrUsage) {
			t.Errorf("%v is not a usage error", err)
		}
	}
}
