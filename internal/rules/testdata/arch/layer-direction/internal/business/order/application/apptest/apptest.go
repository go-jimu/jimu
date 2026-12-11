// Package apptest is the test support of the order use cases.
package apptest

import (
	_ "example.com/svc/internal/pkg/runtime/database"              // want "The use case depends on a runtime implementation"
	_ "example.com/svc/internal/pkg/runtime/database/databasetest" // allowed: test support uses a runtime module's test support
)
