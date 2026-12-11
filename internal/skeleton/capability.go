package skeleton

import (
	"errors"
	"fmt"
	"io/fs"
	"path"
	"slices"
	"strings"

	"github.com/go-jimu/jimu/internal/project"
	"golang.org/x/mod/module"
)

// ErrUnknownCapability marks a capability name the registry does not hold.
var ErrUnknownCapability = errors.New("unknown capability")

// Capability is an optional layer on the base, named after its layer directory.
type Capability struct {
	Name string
	// Package is the directory under internal/pkg/runtime the layer creates, whose presence means the service has the capability.
	Package string
	Implies []string
}

// Capabilities lists every capability in the order their layers render, which orders their slot text.
var Capabilities = []Capability{
	{Name: "outbox", Package: "outbox"},
	{Name: "idempotency", Package: "idempotency"},
	{Name: "messaging", Package: "messagebus", Implies: []string{"outbox"}},
	{Name: "tasks", Package: "task"},
}

// Slots a capability layer fills, each a file slots/<slot>.tmpl.
const (
	SlotRequire  = "go.require"
	SlotImport   = "main.import"
	SlotOption   = "main.option"
	SlotModule   = "main.module"
	SlotDefaults = "defaults"
	SlotSchema   = "schema"
)

// Lookup returns the capability named name.
func Lookup(name string) (Capability, bool) {
	i := slices.IndexFunc(Capabilities, func(c Capability) bool { return c.Name == name })
	if i < 0 {
		return Capability{}, false
	}
	return Capabilities[i], true
}

// Slot returns the template of the text capability adds to slot on database, from the layer's part for that database or its shared part, and false when the capability fills no such slot.
func Slot(capability, slot string, database project.Database) (string, bool) {
	for _, dir := range []string{path.Join(capability, string(database)), capability} {
		name := path.Join(dir, "slots", slot+".tmpl")
		if _, err := fs.Stat(FS, name); err == nil {
			return name, true
		}
	}
	return "", false
}

// Guide returns the template of the guide to using capability in a bounded context, which add capability renders.
func Guide(capability string) string {
	return path.Join(capability, "guide.md.tmpl")
}

// CapabilityPatch returns the template of the Intent, Compatibility and Reversal header of the patch that creates capability's tables.
func CapabilityPatch(capability string) string {
	return path.Join(capability, "patch.sql.tmpl")
}

// ServiceName returns the last element of modulePath without its major version suffix, which templates see as .Name.
func ServiceName(modulePath string) string {
	prefix, _, ok := module.SplitPathVersion(modulePath)
	if !ok {
		prefix = modulePath
	}
	return path.Base(prefix)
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
