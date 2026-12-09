# Shipped timeouts fit together

The defaults in `configs/<entry>/defaults.yml` keep three budgets, read with
`${VAR:default}` resolved to its default:

| Budget | Why |
|---|---|
| `kafka.max-poll-records × kafka.handler-timeout < 60s` | a batch ends within the consumer group's 60s rebalance timeout, so a slow batch keeps its partitions |
| `idempotency.retention >= idempotency.lease` | a completed request replays its response for at least as long as a running one holds its lease |
| `outbox.max-backoff >= outbox.min-backoff` | the Relay's backoff grows from the minimum up to the maximum |

Deployment manifests (grace periods, Kubernetes probes) belong to the
deployment and are outside this check.

## Example

```yaml
kafka:
  handler-timeout: ${KAFKA_HANDLER_TIMEOUT:5s}
  max-poll-records: 10
idempotency:
  lease: 30s
  retention: 24h
outbox:
  min-backoff: 1s
  max-backoff: 5m
```

```go
func (o Option) Validate() error {
	if time.Duration(o.MaxPollRecords)*o.HandlerTimeout >= 60*time.Second {
		return oops.Errorf("kafka.max-poll-records × kafka.handler-timeout must stay below 60s")
	}
	return nil
}
```

## Moving existing code

- Lower `max-poll-records` or `handler-timeout` until their product is below
  60s; a handler that needs longer hands the work to a task.
- Raise `idempotency.retention` to at least `lease`.
- Swap or raise `outbox.max-backoff` so it is at least `min-backoff`.
