# Events carry explicit snake_case json tags

Every exported field of a Domain Event carries a `json` tag with a
snake_case name (or `json:"-"`). The outbox stores events as JSON and
publication translates them later, possibly after a deploy that renamed a
Go field; explicit tags keep stored records and published payloads
readable across that change.

## Example

```go
type UserRegistered struct {
	UserID     string    `json:"user_id"`
	Email      string    `json:"email"`
	OccurredAt time.Time `json:"occurred_at"`
}

func (UserRegistered) Kind() event.Kind { return "user.registered" }
```

## Moving existing code

- Tag each field with its snake_case name. Untagged fields are stored
  under the Go field name (`UserID`), so for an event with pending outbox
  records, drain the outbox before the change ships, or let the handlers
  accept both names for one release.
- Embedded structs are flattened by `encoding/json`; tag their fields where
  they are declared.
