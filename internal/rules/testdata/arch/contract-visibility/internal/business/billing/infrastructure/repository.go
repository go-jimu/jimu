package infrastructure

import (
	_ "example.com/svc/gen/billing/private/v1" // want "call it from an ACL \\(<other>_acl.go\\) behind a port of the calling context"
	_ "example.com/svc/gen/order/private/v1"   // want "contract order.private.v1"
)
