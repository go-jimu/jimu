// Package clocktest holds the clock tests drive.
package clocktest

import (
	_ "example.com/svc/internal/jimu/database" // allowed: a test support package builds the runtime its subject runs on
	_ "example.com/svc/internal/pkg/clock"     // allowed
)
