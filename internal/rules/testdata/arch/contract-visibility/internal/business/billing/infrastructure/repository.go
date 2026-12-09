package infrastructure

import (
	_ "example.com/svc/gen/billing/private/v1" // want "call it from a Port adapter in infrastructure"
	_ "example.com/svc/gen/order/private/v1"   // allowed: any infrastructure file may adapt another context's contract
)
