// Package runtime runs the service; see "Shutdown" in README.md. // allowed
package runtime

// Stop drains requests, as "Contracts and
// exposure" in README.md says. // allowed
func Stop() {}

// Start follows "Startup" in README.md. // want "comment cites \"Startup\" in README.md, which has no such heading"
func Start() {}

// Drain follows "Not a heading" in README.md. // want "cites \"Not a heading\""
func Drain() {}

// Lowercase follows "shutdown" in README.md. // want "Cite the current heading \\(\"Shutdown\"\\)"
func Lowercase() {}

// Restart stops the service and starts it again.
// It waits for every request in flight first, then
// follows "Restarting" in README.md. // want "cites \"Restarting\" in README.md, which has no such heading"
func Restart() {}

// Reload rereads the configuration, as "Reloading" in README.md says. // want "cites \"Reloading\""
// After it, "Reload signals" in README.md lists the signals. // want "cites \"Reload signals\""
func Reload() {}
