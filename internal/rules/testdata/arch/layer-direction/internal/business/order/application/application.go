package application

import (
	_ "example.com/svc/internal/business/order/application/query" // allowed
	_ "example.com/svc/internal/business/order/domain"            // allowed
	_ "example.com/svc/internal/business/order/infrastructure"    // want "The use case depends on an adapter"
	_ "example.com/svc/internal/jimu/database"                     // want "The use case depends on a runtime implementation"
)
