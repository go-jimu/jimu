# Value events validate through a value receiver

A Domain Event declared as a value type (`type OrderPaid struct{...}` with
`Kind()` on the value) declares `Validate() error` on the value receiver
too. Events travel as values through `DispatchAll`, the Outbox codec and
the handlers; with a value receiver, the event value itself satisfies the
validation interface, so every copy is validated.

## Example

```go
type OrderPaid struct {
	OrderID    string    `json:"order_id"`
	OccurredAt time.Time `json:"occurred_at"`
}

func (OrderPaid) Kind() event.Kind { return "order.paid" }

func (e OrderPaid) Validate() error {
	if e.OrderID == "" {
		return ErrInvalidOrder
	}
	return nil
}
```

## Moving existing code

- Change the receiver of `Validate` from `*Event` to `Event`. Validation
  reads fields only, so the body stays as it is.
