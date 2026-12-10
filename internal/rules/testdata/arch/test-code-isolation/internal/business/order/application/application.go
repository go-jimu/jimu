// Package application holds the order use cases.
package application

import (
	_ "testing" // want "Code the service runs on imports test code"

	_ "example.com/svc/internal/business/order/application/ordertest" // want "Code the service runs on imports test code"
	_ "github.com/stretchr/testify/mock"                              // want "Code the service runs on imports test code"
)
