package http

import (
	_ "example.com/svc/internal/business/order/application" // allowed
	_ "example.com/svc/internal/pkg/runtime/actor"                  // allowed: transport reads the verified caller from an auth runtime module
)
