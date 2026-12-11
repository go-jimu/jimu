package application

import (
	_ "example.com/svc/internal/business/order/application/query" // allowed
	_ "example.com/svc/internal/business/order/domain"            // allowed
	_ "example.com/svc/internal/business/order/infrastructure"    // want "The use case depends on an adapter"
	_ "example.com/svc/internal/pkg/runtime/database"                     // want "The use case depends on a runtime implementation"
	_ "example.com/svc/internal/money"                            // want "The context depends on code outside every context and internal/pkg"
	_ "example.com/svc/internal/pkg/clients/github"               // want "The use case speaks another system's language through its client"
)
