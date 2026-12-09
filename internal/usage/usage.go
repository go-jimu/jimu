package usage

import "errors"

// ErrUsage is what every usage error matches with errors.Is.
var ErrUsage = errors.New("usage error")

// Wrap marks err as a usage error, keeping its message; Wrap(nil) is nil.
func Wrap(err error) error {
	if err == nil {
		return nil
	}
	return marked{err}
}

// New returns a usage error with the given text.
func New(text string) error {
	return marked{errors.New(text)}
}

type marked struct{ err error }

func (e marked) Error() string        { return e.err.Error() }
func (e marked) Unwrap() error        { return e.err }
func (e marked) Is(target error) bool { return target == ErrUsage }
