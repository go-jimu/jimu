package messagehandler

import (
	_ "example.com/svc/internal/business/order/application"    // allowed
	_ "example.com/svc/internal/business/order/infrastructure" // want "Transport depends on application and domain"
	_ "example.com/svc/internal/pkg/database"                  // want "Transport depends on application, domain and its contracts"
)
