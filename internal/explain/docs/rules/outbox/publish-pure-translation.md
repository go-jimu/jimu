# Publish translators are pure functions of the event

A translator passed to `publish.Bind` reads the Domain Event alone: it sets
`Payload` and `OccurredAt` from the event, and every other field from the
event too. The Outbox runs the translator again on every retry and on
records an older version wrote, so the same event always becomes the same
message, and consumers see when the fact happened.

## Example

```go
func UserRegistered(created domain.UserCreated) publish.Outgoing {
	return publish.Outgoing{
		FactID: created.UserID,
		Payload: &userintegrationv1.UserRegisteredV1{
			UserId:     created.UserID,
			OccurredAt: timestamppb.New(created.OccurredAt),
		},
		Key:        created.UserID,
		OccurredAt: created.OccurredAt,
	}
}
```

## Moving existing code

- `time.Now()` in the translator: add an `OccurredAt` field to the Domain
  Event, set it where the aggregate raises the event, and read it here.
- A missing `Payload` or `OccurredAt`: set both from the event.
