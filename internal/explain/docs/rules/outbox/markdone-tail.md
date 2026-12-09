# MarkDone closes the handler's transaction

A must-run Event Handler that writes in its own transaction calls
`outbox.MarkDone(ctx)` as the last step of that transaction callback. The
Outbox record then completes in the same commit as the handler's writes: a
crash before the commit leaves both undone and the handler runs again,
and a commit settles both at once.

## Example

```go
func (h *Invoicing) Handle(ctx context.Context, paid domain.OrderPaid) error {
	invoice := domain.NewInvoice(paid.OrderID)
	return h.transactor.Within(ctx, func(ctx context.Context) error {
		if err := h.invoices.Save(ctx, invoice); err != nil {
			return err
		}
		return outbox.MarkDone(ctx)
	})
}
```

## Moving existing code

- `MarkDone` before other writes: move the writes ahead of it and return
  its error last.
- `MarkDone` outside any transaction: open `Within` around the handler's
  writes and call `MarkDone` at its end; a handler with only external work
  returns nil and lets the Outbox mark the record done.
