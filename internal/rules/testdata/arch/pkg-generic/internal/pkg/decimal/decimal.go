// Package decimal is fixed-point arithmetic.
package decimal

// Amount is a fixed-point number. // allowed: the generic part a domain type wraps
type Amount struct {
	Units int64
	Scale int8
}
