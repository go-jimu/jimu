package infrastructure

import (
	_ "example.com/svc/internal/business/order/application/query"    // allowed
	_ "example.com/svc/internal/business/order/transport/connectrpc" // want "Two adapters share a concept that sits in one of them"
	_ "example.com/svc/internal/money"                               // allowed: an adapter reads a package outside the homes, which arch/program-boundary holds to a wire contract
	_ "example.com/svc/internal/pkg/runtime/database"                        // allowed
)
