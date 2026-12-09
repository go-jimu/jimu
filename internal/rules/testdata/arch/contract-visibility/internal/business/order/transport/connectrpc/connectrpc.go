package connectrpc

import (
	_ "example.com/svc/gen/google/type"      // allowed: third-party descriptors are not contracts
	_ "example.com/svc/gen/legacy/v1"        // allowed
	_ "example.com/svc/gen/order/private/v1" // allowed
	_ "example.com/svc/gen/order/public/v1"  // allowed
)
