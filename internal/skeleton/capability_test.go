package skeleton_test

import (
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/go-jimu/jimu/internal/skeleton"
)

func TestResolveAddsImpliedCapabilitiesInRegistryOrder(t *testing.T) {
	got, err := skeleton.Resolve([]string{"tasks", "messaging", "tasks"})
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"outbox", "messaging", "tasks"}; !slices.Equal(got, want) {
		t.Fatalf("Resolve = %q, want %q", got, want)
	}
}

func TestResolveRejectsAnUnknownCapability(t *testing.T) {
	_, err := skeleton.Resolve([]string{"cache"})
	if !errors.Is(err, skeleton.ErrUnknownCapability) || !strings.Contains(err.Error(), "outbox, idempotency, messaging, tasks") {
		t.Fatalf("err = %v, want ErrUnknownCapability naming the known ones", err)
	}
}

// Four capabilities make 16 subsets; the 4 with messaging but not outbox resolve to another, leaving 12.
func TestCombinationsAreTheDistinctResolvedSets(t *testing.T) {
	combinations := skeleton.Combinations()
	if len(combinations) != 12 {
		t.Fatalf("len = %d, want 12: %q", len(combinations), combinations)
	}
	if len(combinations[0]) != 0 {
		t.Errorf("first = %q, want the base alone", combinations[0])
	}
	for _, c := range combinations {
		if slices.Contains(c, "messaging") && !slices.Contains(c, "outbox") {
			t.Errorf("%q has messaging without outbox", c)
		}
	}
}
