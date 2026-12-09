// Package outbox is a capability.
package outbox

// Config is the outbox section.
type Config struct{}

// Validate checks the section.
func (c Config) Validate() error { return nil }

// Module provides the capability.
var Module = 1
