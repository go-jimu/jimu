// Package cache is a capability.
package cache

// Config is the cache section.
type Config struct{}

// Validate checks the section.
func (c Config) Validate() error { return nil }

// Module provides the capability.
var Module = 1
