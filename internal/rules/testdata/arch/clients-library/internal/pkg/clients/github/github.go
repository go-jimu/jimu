// Package github is the client of the code host.
package github

import (
	_ "net/http" // allowed: a client speaks to its system

	_ "example.com/svc/internal/business/order"       // want "A client of another system depends on the service that uses it"
	_ "example.com/svc/internal/conductor"            // want "Keep in the client the system's wire types and calls"
	_ "example.com/svc/internal/pkg/clients/oauth"    // allowed: another client
	_ "example.com/svc/internal/pkg/clock"            // allowed: a shared component
	_ "example.com/svc/internal/pkg/runtime/database" // want `internal/pkg/clients/github imports example.com/svc/internal/pkg/runtime/database\. A client of another system depends on the service that uses it`
)
