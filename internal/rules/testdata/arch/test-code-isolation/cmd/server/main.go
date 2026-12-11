// Command server is the service's entry.
package main

import (
	_ "net/http/httptest" // want "Code the service runs on imports test code"
	_ "testing/fstest"    // want "Code the service runs on imports test code"

	_ "example.com/svc/internal/pkg/runtime/contest" // want "Code the service runs on imports test code"
	_ "example.com/svc/internal/pkg/runtime/latest"  // allowed: the name ends in test by chance and is known
)

func main() {}
