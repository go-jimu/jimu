package infrastructure

import (
	_ "example.com/svc/gen/order/integration/v1" // allowed: the owner publishes from any infrastructure package
	_ "example.com/svc/gen/order/task/v1"        // want "The task contract travels beyond the use case that enqueues it"
)
