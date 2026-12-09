// Package pkg runs the service; see "Shutdown" in README.md. // allowed
package pkg

// Stop drains requests, as "Contracts and
// exposure" in README.md says. // allowed
func Stop() {}

// Start follows "Startup" in README.md. // want "comment cites \"Startup\" in README.md, which has no such heading"
func Start() {}

// Drain follows "Not a heading" in README.md. // want "cites \"Not a heading\""
func Drain() {}

// Lowercase follows "shutdown" in README.md. // want "Cite the current heading \\(\"Shutdown\"\\)"
func Lowercase() {}
