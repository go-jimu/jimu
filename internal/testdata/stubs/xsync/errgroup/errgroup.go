// Package errgroup stands in for golang.org/x/sync/errgroup.
package errgroup

// Group runs functions and keeps the first error.
type Group struct{ err error }

// Go runs f.
func (g *Group) Go(f func() error) {
	if err := f(); err != nil && g.err == nil {
		g.err = err
	}
}

// Wait returns the first error a function returned.
func (g *Group) Wait() error { return g.err }
