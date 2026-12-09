package infrastructure

import (
	_ "example.com/svc/gen/billing/private/v1" // want "call it from an <other>_acl.go file in infrastructure"
	_ "example.com/svc/gen/order/private/v1"   // want "contract order.private.v1"
)
