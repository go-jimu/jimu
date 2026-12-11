// Package cache is a capability.
package cache

// Settings is the cache section.
type Settings struct{}

// Validate checks the section.
func (c Settings) Validate() error { return nil }

// Config names the section's type as entries read it; the alias has the Validate of Settings.
type Config = Settings

// Module provides the capability.
var Module = 1
