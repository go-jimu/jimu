# Lifecycle starts after every module

The entry's fx options list `pkg.Lifecycle` after `pkg.Module`, every
capability module and every context module. Lifecycle starts the runtimes
(relay, consumers, workers, the RPC server) in one hook; listing it last
lets every module bind its handlers first, so the first message, task or
request already finds its handler.

## Example

```go
func application(option Option) fx.Option {
	return fx.Options(
		fx.Supply(option),
		pkg.Module,
		outbox.Module,
		messagebus.Module,
		user.Module,
		notification.Module,
		pkg.Lifecycle,
		fx.StartTimeout(15*time.Second),
	)
}
```

## Moving existing code

- A module after `pkg.Lifecycle`: move it above `pkg.Lifecycle`. Plain
  options such as `fx.StartTimeout` may stay after it.
