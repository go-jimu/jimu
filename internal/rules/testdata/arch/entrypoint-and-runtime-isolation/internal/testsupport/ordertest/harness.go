// Package ordertest composes the order context for integration tests.
package ordertest

import (
	_ "example.com/svc/internal/business/order/application" // allowed: test support composes a context's layers as a _test.go file does
)
