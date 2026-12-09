package application

import (
	_ "example.com/svc/gen/legacy/v1"            // want "Application speaks an external contract"
	_ "example.com/svc/gen/order/integration/v1" // want "The integration contract reaches past its boundary adapter"
	_ "example.com/svc/gen/order/private/v1"     // want "The contract reaches past its boundary adapter"
	_ "example.com/svc/gen/order/task/v1"        // want "The task contract travels beyond its builder and its handler"
)
