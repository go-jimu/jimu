// Package protocol is the wire contract between the service and the agent. // allowed: both programs run it and it stands on value libraries
package protocol

import (
	"net/http"
	"time"
)

// Request is one command to the agent.
type Request struct {
	At     time.Time
	Header http.Header
}
