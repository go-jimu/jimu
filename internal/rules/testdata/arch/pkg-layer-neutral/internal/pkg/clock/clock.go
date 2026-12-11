// Package clock is where the service reads the time.
package clock

import (
	"time" // allowed

	_ "github.com/go-jimu/components/validation" // allowed: what domain may import
)

// Clock tells the current time.
type Clock interface {
	Now() time.Time
}
