// Package uuid is a stub for jimu lint fixtures.
package uuid

// UUID is a stub identifier.
type UUID [16]byte

// String returns the stub's text form.
func (u UUID) String() string { return "" }

// New returns a random UUID.
func New() UUID { return UUID{} }

// NewString returns a random UUID as text.
func NewString() string { return "" }

// NewRandom returns a random UUID.
func NewRandom() (UUID, error) { return UUID{}, nil }

// NewV7 returns a time-ordered UUID.
func NewV7() (UUID, error) { return UUID{}, nil }

// Must returns u or panics on err.
func Must(u UUID, err error) UUID {
	if err != nil {
		panic(err)
	}
	return u
}

// Parse decodes s.
func Parse(s string) (UUID, error) { return UUID{}, nil }
