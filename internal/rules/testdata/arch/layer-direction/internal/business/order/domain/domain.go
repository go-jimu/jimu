package domain

import (
	_ "example.com/svc/internal/business/order/application/query" // want "Domain depends on how it is used or stored"
	_ "example.com/svc/internal/business/order/domain/value"      // allowed
	_ "example.com/svc/internal/business/order/pricing"           // allowed: arch/no-generic-package-names reports the package beside the layers
)
