# Conversions copy shared storage

`convert.go` copies `[]byte`, slices and maps when it moves them between a
domain aggregate and its DO. Each side then owns its storage: a later
change to the aggregate leaves the stored DO as it was read, and a reused
DO buffer leaves the aggregate intact.

## Example

```go
func orderToDO(order *domain.Order) *orderDO {
	return &orderDO{
		ID:       order.ID,
		Lines:    slices.Clone(order.Lines),
		Metadata: maps.Clone(order.Metadata),
		Payload:  bytes.Clone(order.Payload),
	}
}
```

## Moving existing code

- Wrap each slice, map or `[]byte` field in `slices.Clone`, `maps.Clone`
  or `bytes.Clone`. Nested slices of structs holding slices need a copy of
  each element too.
