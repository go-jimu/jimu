// Package agent is the program a sandbox runs. // allowed: another program uses what it needs
package agent

import (
	_ "net/http"
	_ "os/exec"

	_ "example.com/svc/internal/agent/protocol"
	_ "example.com/svc/internal/agent/wire"
)
