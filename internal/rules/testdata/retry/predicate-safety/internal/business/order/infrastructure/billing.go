// Package infrastructure reaches billing.
package infrastructure

import (
	"context"
	"errors"

	"github.com/go-jimu/components/retry"
	"github.com/go-jimu/components/transaction"
)

var errUnavailable = errors.New("billing unavailable")

// Charge retries the charge.
func Charge(ctx context.Context, charge func(context.Context) error) error {
	if err := retry.Do(ctx, charge, retry.WithErrors(errUnavailable)); err != nil { // allowed
		return err
	}
	if err := retry.Do(ctx, charge); err != nil { // want `retry.Do retries every error`
		return err
	}
	if err := retry.Do(ctx, charge, retry.WithErrors(transaction.ErrOutcomeUnknown)); err != nil { // want `retry.WithErrors retries transaction.ErrOutcomeUnknown`
		return err
	}
	if err := retry.Do(ctx, charge, retry.WithIf(func(err error) bool { return err != nil })); err != nil { // want `retry.WithIf gets a predicate that is always true`
		return err
	}
	if err := retry.Do(ctx, charge, retry.WithIf(func(err error) bool { return errors.Is(err, errUnavailable) })); err != nil { // allowed
		return err
	}
	return retry.Do(ctx, charge, retry.WithIf(func(error) bool { return true })) // want `retry.WithIf gets a predicate that is always true`
}
