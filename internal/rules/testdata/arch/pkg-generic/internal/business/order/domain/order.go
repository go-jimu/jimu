package domain

import _ "example.com/svc/internal/pkg/clock" // allowed: domain imports internal/pkg

// Actor is who acts on an Order.
type Actor struct{ UserID string }
