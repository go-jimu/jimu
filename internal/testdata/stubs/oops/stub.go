// Package oops is a stub for jimu lint fixtures.
package oops

import "fmt"

// Stub keeps the package non-empty.
const Stub = 1

// OopsErrorBuilder mirrors the oops type.
type OopsErrorBuilder struct{}

// With mirrors the oops function.
func With(kv ...any) OopsErrorBuilder { return OopsErrorBuilder{} }

// Wrap mirrors the oops function.
func Wrap(err error) error { return err }

// Wrapf mirrors the oops function.
func Wrapf(err error, format string, args ...any) error { return err }

// Errorf mirrors the oops function.
func Errorf(format string, args ...any) error { return fmt.Errorf(format, args...) }

// New mirrors the oops function.
func New(message string) error { return fmt.Errorf("%s", message) }

// With mirrors the oops method.
func (o OopsErrorBuilder) With(kv ...any) OopsErrorBuilder { return o }

// Wrap mirrors the oops method.
func (o OopsErrorBuilder) Wrap(err error) error { return err }

// Wrapf mirrors the oops method.
func (o OopsErrorBuilder) Wrapf(err error, format string, args ...any) error { return err }

// Errorf mirrors the oops method.
func (o OopsErrorBuilder) Errorf(format string, args ...any) error {
	return fmt.Errorf(format, args...)
}

// New mirrors the oops method.
func (o OopsErrorBuilder) New(message string) error { return fmt.Errorf("%s", message) }
