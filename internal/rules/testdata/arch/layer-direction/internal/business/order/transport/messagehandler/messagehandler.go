package messagehandler

import (
	_ "example.com/svc/internal/business/order/application"    // allowed
	_ "example.com/svc/internal/business/order/infrastructure" // want "The handler reaches past the use case into an adapter"
	_ "example.com/svc/internal/pkg/runtime/database"                  // allowed
)
