package project

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"maps"
	"slices"
)

// Fingerprint returns a hash of every fact the model holds, so a cached lint result is reused only under the same facts.
func (m *Model) Fingerprint() (string, error) {
	h := sha256.New()
	fmt.Fprintf(h, "module %s\nroot %s\n", m.Module, m.Root)
	for _, c := range slices.Sorted(maps.Keys(m.capabilities)) {
		fmt.Fprintf(h, "capability %s\n", c)
	}
	for _, path := range slices.Sorted(maps.Keys(m.contracts)) {
		fmt.Fprintf(h, "contract %s %+v\n", path, m.contracts[path])
	}
	for _, path := range sortedKeys(m.imported) {
		fmt.Fprintf(h, "import %s\n", path)
	}
	for _, ctx := range sortedKeys(m.contexts) {
		fmt.Fprintf(h, "context %s\n", ctx)
	}
	for _, pkg := range sortedKeys(m.pkgs) {
		fmt.Fprintf(h, "pkg %s\n", pkg)
	}
	for _, path := range slices.Sorted(maps.Keys(m.names)) {
		fmt.Fprintf(h, "name %s %s\n", path, m.names[path])
	}
	for _, path := range slices.Sorted(maps.Keys(m.modules)) {
		fmt.Fprintf(h, "dependency %s %s\n", path, m.modules[path])
	}
	artifacts, err := json.Marshal(m.Artifacts)
	if err != nil {
		return "", fmt.Errorf("fingerprint the artifacts: %w", err)
	}
	fmt.Fprintf(h, "artifacts %s\n", artifacts)
	return hex.EncodeToString(h.Sum(nil)), nil
}
