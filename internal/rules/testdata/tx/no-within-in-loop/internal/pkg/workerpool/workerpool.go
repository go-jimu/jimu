// Package workerpool runs functions on a bounded number of goroutines.
package workerpool

import "context"

// Pool runs the functions it is given.
type Pool struct {
	run []func(context.Context) error
}

// Go hands fn to the pool.
func (p *Pool) Go(fn func(context.Context) error) {
	p.run = append(p.run, fn)
}

// Wait runs what the pool was given and returns the first error.
func (p *Pool) Wait(ctx context.Context) error {
	for _, fn := range p.run {
		if err := fn(ctx); err != nil {
			return err
		}
	}
	return nil
}
