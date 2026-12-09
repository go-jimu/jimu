package application

import (
	_ "example.com/svc/gen/legacy/v1"            // want "Contracts named outside"
	_ "example.com/svc/gen/order/integration/v1" // want "An integration contract is published from its own context.s infrastructure/publication"
	_ "example.com/svc/gen/order/private/v1"     // want "A private or public contract is served by its own context.s transport"
	_ "example.com/svc/gen/order/task/v1"        // want "A task contract is built in its context.s application/task"
)
