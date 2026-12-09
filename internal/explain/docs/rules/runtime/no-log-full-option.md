# The entry logs settings field by field

The entry (`cmd/*`) logs the settings an operator needs as single fields,
such as the listen address or the enabled capabilities. The `Option`
struct also holds DSNs, passwords and tokens, so logging it whole would
copy them into the log store; single fields keep the record useful and
safe.

## Example

```go
slog.Info("starting application",
	slog.String("addr", option.Connect.Addr),
	slog.Bool("outbox", option.Outbox.Enabled),
)
```

## Moving existing code

- Replace the `Option` argument with the fields worth logging, each as a
  `slog` attribute.
