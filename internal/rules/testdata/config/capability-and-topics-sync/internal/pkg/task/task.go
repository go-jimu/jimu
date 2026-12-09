// Package task is a capability.
package task

// Config is the task section.
type Config struct{}

// Validate checks the section.
func (c *Config) Validate() error { return nil }

// Module provides the capability.
var Module = 1
