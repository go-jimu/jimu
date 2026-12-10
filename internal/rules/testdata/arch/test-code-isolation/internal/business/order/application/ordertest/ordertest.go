// Package ordertest holds what the order tests share.
package ordertest

import (
	_ "net/http/httptest" // allowed: a test support package uses another
	_ "testing"           // allowed: a test support package takes testing.TB

	_ "github.com/stretchr/testify/mock" // allowed
)
