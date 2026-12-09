# A context maps only the tables it owns

A table's `-- Owner:` is the one context (or `internal/pkg` package) whose
DOs map it with `TableName()`. Other contexts read that data through the
owner's published contract or an ACL, so the owner can change its schema
without breaking them and its invariants hold on every write.

Table names found in constant SQL strings of another context are reported
as warnings even when the rule is stable: the check is a heuristic over
string literals that start with `SELECT`, `INSERT`, `UPDATE`, `DELETE`,
`REPLACE` or `WITH`. Exempt a coincidence with scope `table:<name>`.

## Example

```go
// internal/business/shipping/infrastructure/order_acl.go
type orderACL struct {
	client orderv1connect.OrderServiceClient
}

func (a *orderACL) Destination(ctx context.Context, orderID string) (domain.Address, error) {
	res, err := a.client.GetOrder(ctx, connect.NewRequest(&orderv1.GetOrderRequest{Id: orderID}))
	if err != nil {
		return domain.Address{}, oops.With("order_id", orderID).Wrap(err)
	}
	return toAddress(res.Msg.GetOrder()), nil
}
```

## Moving existing code

- A DO in context A that maps B's table: replace its reads with a port in A
  implemented by an ACL that calls B's contract; move writes into B behind a
  use case.
- When A really is the only context that maps the table, change the
  table's `-- Owner:` to A.
- Constant SQL that joins another context's table: split the query, read the
  other part through the owner's contract, or keep a projection table owned
  by A that an event handler fills from B's events.
