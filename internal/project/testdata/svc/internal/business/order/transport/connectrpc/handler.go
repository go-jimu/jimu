package connectrpc

import (
	_ "example.com/svc/gen/google/type"
	_ "example.com/svc/gen/legacy/v1"
	_ "example.com/svc/gen/order/integration/v1"
	_ "example.com/svc/gen/order/private/v1"
	_ "example.com/svc/gen/order/private/v1/orderv1connect"
	_ "example.com/svc/gen/order/public/v1"
	_ "example.com/svc/gen/order/task/v1"
)
