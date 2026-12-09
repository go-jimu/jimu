package application

import (
	_ "example.com/svc/gen/billing/task/v1"              // want "a task contract is internal to the context that enqueues and handles it"
	_ "example.com/svc/internal/business/billing/domain" // want "imports example.com/svc/internal/business/billing/domain. This context borrows the other context.s model"
	_ "example.com/svc/internal/business/order/domain"   // allowed
)
