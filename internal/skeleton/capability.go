package skeleton

import (
	"errors"
	"fmt"
	"slices"
	"strings"
)

// ErrUnknownCapability marks a capability name the registry does not hold.
var ErrUnknownCapability = errors.New("unknown capability")

// Capability is an optional layer on the base, named after its layer directory.
type Capability struct {
	Name    string
	Implies []string
}

// Capabilities lists every capability in the order their layers render, which orders their slot text.
var Capabilities = []Capability{
	{Name: "outbox"},
	{Name: "idempotency"},
	{Name: "messaging", Implies: []string{"outbox"}},
	{Name: "tasks"},
}

// Resolve returns the named capabilities with everything they imply, in registry order.
func Resolve(names []string) ([]string, error) {
	chosen := map[string]bool{}
	pending := slices.Clone(names)
	for len(pending) > 0 {
		name := pending[0]
		pending = pending[1:]
		i := slices.IndexFunc(Capabilities, func(c Capability) bool { return c.Name == name })
		if i < 0 {
			return nil, fmt.Errorf("%w %q; choose from %s", ErrUnknownCapability, name, strings.Join(Names(), ", "))
		}
		if !chosen[name] {
			chosen[name] = true
			pending = append(pending, Capabilities[i].Implies...)
		}
	}
	var resolved []string
	for _, c := range Capabilities {
		if chosen[c.Name] {
			resolved = append(resolved, c.Name)
		}
	}
	return resolved, nil
}

// Layers returns the layers that render a service with the resolved capabilities: Base first.
func Layers(capabilities []string) []string {
	return append([]string{Base}, capabilities...)
}

// Names returns every capability name in registry order.
func Names() []string {
	names := make([]string, len(Capabilities))
	for i, c := range Capabilities {
		names[i] = c.Name
	}
	return names
}

// Combinations returns every distinct resolved capability set, the empty set first.
func Combinations() [][]string {
	seen := map[string]bool{}
	var combinations [][]string
	for mask := range 1 << len(Capabilities) {
		var names []string
		for i, c := range Capabilities {
			if mask&(1<<i) != 0 {
				names = append(names, c.Name)
			}
		}
		resolved, err := Resolve(names)
		if err != nil {
			panic(err)
		}
		key := strings.Join(resolved, ",")
		if !seen[key] {
			seen[key] = true
			combinations = append(combinations, resolved)
		}
	}
	return combinations
}
