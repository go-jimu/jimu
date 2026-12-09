// Package messagebus is a capability.
package messagebus

// Option is the messagebus section.
type Option struct{}

// Validate checks the section.
func (c Option) Validate() error { return nil }

// Module provides the capability.
var Module = 1
