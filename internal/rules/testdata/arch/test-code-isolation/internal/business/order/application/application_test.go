package application_test

import (
	"testing" // allowed: a _test.go file

	_ "example.com/svc/internal/business/order/application/ordertest" // allowed
	_ "github.com/stretchr/testify/mock"                              // allowed
)

func TestNothing(*testing.T) {}
