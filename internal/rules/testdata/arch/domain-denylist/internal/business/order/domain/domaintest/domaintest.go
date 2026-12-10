// Package domaintest is the test support of the order model.
package domaintest

import (
	_ "example.com/svc/internal/pkg/clock"           // want "Domain depends on a runtime implementation"
	_ "example.com/svc/internal/pkg/clock/clocktest" // allowed: test support uses a runtime module's test support
)
