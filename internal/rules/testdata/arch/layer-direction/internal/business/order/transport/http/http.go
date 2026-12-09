package http

import (
	_ "example.com/svc/internal/business/order/application" // allowed
	_ "example.com/svc/internal/pkg/actor"                  // allowed: transport reads the verified caller from an auth runtime module
)
