package domain

import (
	_ "example.com/svc/internal/pkg/clock"  // allowed: domain imports a shared component
	_ "example.com/svc/internal/pkg/httpx"  // global `^internal/business/order/domain imports internal/pkg/httpx, which imports net/http and uses http.DefaultClient\. The domain model describes how a capability is reached`
	_ "example.com/svc/internal/pkg/secret" // allowed: the component uses the values of log/slog alone
)

// Actor is who acts on an Order.
type Actor struct{ UserID string }
