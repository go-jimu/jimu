// Package wire sends requests to the agent.
package wire

import "net/http" // global `^internal/agent/wire, which cmd/server and cmd/agent both run, imports net/http and uses http.DefaultClient\. Two programs share code that does more than describe what passes between them`

// Send posts a request.
func Send(url string) { _, _ = http.DefaultClient.Get(url) }
