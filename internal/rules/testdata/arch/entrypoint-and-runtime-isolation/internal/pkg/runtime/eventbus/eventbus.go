package eventbus

import (
	_ "example.com/identityidl/auth/public/v1"              // allowed: a message-only contract its issuer publishes
	_ "example.com/svc/gen/order/integration/v1"            // want "let its module register it with internal/pkg/runtime"
	_ "example.com/svc/internal/business/order/application" // want "Shared runtime depends on one context"
	_ "example.com/svc/internal/pkg/runtime/database"               // allowed
	_ "github.com/go-jimu/components/event"                 // allowed
)
