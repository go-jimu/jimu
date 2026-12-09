package connectrpc

import (
	_ "example.com/svc/gen/billing/private/v1" // allowed
	_ "example.com/svc/gen/order/private/v1"   // want "contract order.private.v1"
)
