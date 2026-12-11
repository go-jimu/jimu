// Package clock holds a time helper with no runtime role.
package clock // global `internal/pkg/runtime/clock exports no Module\. The package sits in the shared runtime without a module`

import "time"

// Now returns the current time.
func Now() time.Time { return time.Now() }
