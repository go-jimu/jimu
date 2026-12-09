package domain

import (
	_ "example.com/svc/internal/business/order/application/query" // want "Domain depends only on its own domain packages"
	_ "example.com/svc/internal/business/order/domain/value"      // allowed
)
