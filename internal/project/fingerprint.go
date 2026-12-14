package project

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"maps"
	"slices"
)

// PackageFingerprint returns a hash of the project-model facts that per-package analyzers read, excluding repository artifacts and unrelated imports.
func (m *Model) PackageFingerprint() string {
	h := sha256.New()
	fmt.Fprintf(h, "module %s\nroot %s\ngenroot %s\n", m.Module, m.Root, m.Artifacts.GenRoot)
	if req, old := m.ComponentsBeforeV1(); old {
		fmt.Fprintf(h, "components-before-v1 %s\n", req.Version)
	}
	for _, c := range slices.Sorted(maps.Keys(m.capabilities)) {
		fmt.Fprintf(h, "capability %s\n", c)
	}
	for _, sym := range []string{"jimupgx.DB", "jimuxorm.DB", "jimumysql.DB"} {
		if m.Uses(sym) {
			fmt.Fprintf(h, "adapter %s\n", sym)
		}
	}
	for _, ctx := range sortedKeys(m.contexts) {
		fmt.Fprintf(h, "context %s\n", ctx)
	}
	for _, ctx := range slices.Sorted(maps.Keys(m.Artifacts.BusinessDirs)) {
		fmt.Fprintf(h, "business-dirs %s %q\n", ctx, m.Artifacts.BusinessDirs[ctx])
	}
	return hex.EncodeToString(h.Sum(nil))
}
