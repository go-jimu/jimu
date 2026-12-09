// Package usage marks errors the caller resolves by changing the request or
// its environment, such as an invalid flag, a taken directory or a missing
// tool; the CLI exits 2 on any error that matches ErrUsage.
//
// create, add, contract and toolchain mark their errors with Wrap or New, and
// the CLI checks ErrUsage once instead of one sentinel per package.
package usage
