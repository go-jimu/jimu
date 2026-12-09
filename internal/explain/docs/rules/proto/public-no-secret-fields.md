# Public contracts carry what outside callers may see

Messages in a `<ctx>.public.v<N>` package reach callers outside the service,
so they carry identifiers, display values and derived facts, and secrets
stay in private contracts or inside the service. A field whose snake_case
name has the word `password`, `passwd`, `secret`, `token`, `credential` or
`credentials` is reported; pagination tokens (`page_token`,
`next_page_token`) are allowed.

The rule warns: a name is a hint, and a reviewed field that only looks
secret can be exempted with its file scope.

## Example

```proto
message Profile {
  string id = 1;
  string display_name = 2;
  bool has_password = 3;
  int64 password_changed_at = 4;
}
```

```go
func toProfile(u *domain.User) *userpublicv1.Profile {
	return &userpublicv1.Profile{Id: u.ID, DisplayName: u.Name, HasPassword: len(u.PasswordHash) > 0}
}
```

## Moving existing code

- Move the secret field to a private contract, or derive what the caller
  needs: a flag, a masked hint, an expiry time.
- Removing a field from a published contract is breaking: reserve its number
  and name in a new `v<N+1>` package, or deprecate it and stop filling it.
