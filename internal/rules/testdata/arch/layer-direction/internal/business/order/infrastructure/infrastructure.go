package infrastructure

import (
	_ "example.com/svc/internal/business/order/application/query"    // allowed
	_ "example.com/svc/internal/business/order/transport/connectrpc" // want "Two adapters share a concept that sits in one of them"
	_ "example.com/svc/internal/money"                               // want "The context depends on code outside every context, internal/jimu and internal/pkg"
	_ "example.com/svc/internal/jimu/database"                        // allowed
)
