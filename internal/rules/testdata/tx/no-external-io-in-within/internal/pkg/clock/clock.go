// Package clock is where the service reads the time.
package clock

import "time"

// Clock tells the current time.
type Clock interface {
	Now() time.Time
}
