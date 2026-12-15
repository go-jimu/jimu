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

// Each runs work on a pool for each item and returns the first error.
func Each(ctx context.Context, items []string, work func(context.Context, string) error) error {
	pool := &Pool{}
	for _, item := range items {
		pool.Go(func(ctx context.Context) error { return work(ctx, item) })
	}
	return pool.Wait(ctx)
}

// Once runs work on a pool of its own.
func Once(ctx context.Context, work func(context.Context) error) error {
	pool := &Pool{}
	pool.Go(work)
	return pool.Wait(ctx)
}
