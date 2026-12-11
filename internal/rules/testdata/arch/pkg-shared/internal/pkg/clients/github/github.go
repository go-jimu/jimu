// Package github is the client of the code host.
package github

import (
	"net/http" // allowed: a client speaks to its system

	"go.uber.org/fx" // want `internal/pkg/clients/github imports go.uber.org/fx\. A library wires itself`

	"example.com/svc/internal/pkg/lock"
)

// Module provides the client.
var Module = fx.Module("github")

// Client calls the code host.
type Client struct{ HTTP *http.Client }

// NewLocker returns a lock the code host keeps.
func NewLocker() lock.Locker { return nil } // want `internal/pkg/clients/github returns lock.Locker from NewLocker, an interface of internal/pkg\. A shared component's interface is implemented where providers are adapted`
