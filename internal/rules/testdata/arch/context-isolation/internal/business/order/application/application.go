package application

import (
	_ "example.com/svc/gen/billing/task/v1"              // want "A task contract belongs to the context that enqueues and handles it"
	_ "example.com/svc/internal/business/billing/domain" // want "imports example.com/svc/internal/business/billing/domain. A context reaches another context"
	_ "example.com/svc/internal/business/order/domain"   // allowed
)
