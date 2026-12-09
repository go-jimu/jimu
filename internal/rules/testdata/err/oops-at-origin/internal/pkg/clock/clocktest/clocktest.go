// Package clocktest supports tests.
package clocktest

import "strconv"

// Parse parses a test fixture value.
func Parse(raw string) (int, error) {
	return strconv.Atoi(raw) // allowed: test support packages are exempt
}
