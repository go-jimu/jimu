package project

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"slices"
)

// Fingerprint returns a hash of every fact the model holds, so a cached lint result is reused only under the same facts.
func (m *Model) Fingerprint() string {
	h := sha256.New()
	fmt.Fprintf(h, "module %s\nroot %s\n", m.Module, m.Root)
	for _, c := range sortedKeys(m.capabilities) {
		fmt.Fprintf(h, "capability %s\n", c)
	}
	for _, path := range sortedKeys(m.contracts) {
		fmt.Fprintf(h, "contract %s %+v\n", path, m.contracts[path])
	}
	for _, path := range sortedKeys(m.imported) {
		fmt.Fprintf(h, "import %s\n", path)
	}
	return hex.EncodeToString(h.Sum(nil))
}

func sortedKeys[K ~string, V any](m map[K]V) []K {
	keys := make([]K, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	slices.Sort(keys)
	return keys
}
