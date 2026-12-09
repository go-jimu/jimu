package domain

import "net/http"

// Order is a fixture aggregate.
type Order struct{ Client *http.Client }

// LegacyTotal is matched by the engine tests' symbol rule.
func (o Order) LegacyTotal() int { return 0 }
