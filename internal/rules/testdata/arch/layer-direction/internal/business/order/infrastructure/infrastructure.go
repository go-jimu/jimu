package infrastructure

import (
	_ "example.com/svc/internal/business/order/application/query"    // allowed
	_ "example.com/svc/internal/business/order/transport/connectrpc" // want "Infrastructure implements domain and application ports"
	_ "example.com/svc/internal/pkg/database"                        // allowed
)
