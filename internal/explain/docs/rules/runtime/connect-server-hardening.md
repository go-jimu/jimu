# The RPC server is bounded and traced outermost

Every `http.Server` sets `ReadHeaderTimeout`, `IdleTimeout` and
`MaxHeaderBytes`, so slow or oversized clients release their connections.
The `otelconnect` interceptor comes first in the interceptor list, so it
wraps the logging carrier and every access log record carries the span's
`trace_id` and `span_id`.

## Example

```go
registry := connect.NewServer(tracing, NewCarrier(logger).Intercept())

httpServer := &http.Server{
	Addr:              option.Addr,
	Handler:           mux,
	ReadHeaderTimeout: 3 * time.Second,
	IdleTimeout:       60 * time.Second,
	MaxHeaderBytes:    16 * 1024,
}
```

## Moving existing code

- Set the missing fields; the values above are the template's.
- Move the `otelconnect` interceptor to the front of the list.
