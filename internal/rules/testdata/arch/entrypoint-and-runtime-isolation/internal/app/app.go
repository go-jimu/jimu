// Package app composes the service's modules for its entries.
package app

import (
	_ "example.com/svc/internal/business/order"             // allowed: a package outside the contexts composes a context's module
	_ "example.com/svc/internal/business/order/application" // want "A package outside the context reaches inside it"
	_ "example.com/svc/internal/pkg/runtime/database"               // allowed
)
