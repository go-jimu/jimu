package eventbus

import (
	_ "example.com/svc/gen/order/integration/v1"            // want "let its module \\(<ctx>.go\\) register it with internal/pkg"
	_ "example.com/svc/internal/business/order/application" // want "Shared runtime depends on one context"
	_ "example.com/svc/internal/pkg/database"               // allowed
	_ "github.com/go-jimu/components/event"                 // allowed
)
