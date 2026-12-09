package infrastructure

import (
	_ "example.com/svc/gen/legacy/v1"                       // allowed
	_ "example.com/svc/gen/order/integration/v1"            // allowed: a Port adapter may send another context's message
	_ "example.com/svc/gen/order/private/v1/orderv1connect" // allowed
)
