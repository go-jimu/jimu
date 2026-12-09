# Transport adapts requests to application calls

A handler in `transport` maps the request to one application use case or
query and maps the result back. Use cases own the domain Repositories and
the Transactor, so every write runs the same validation, transaction and
event dispatch whichever transport calls it.

## Example

```go
type Handler struct {
	app   *application.Application
	users *query.Users
}

func (h *Handler) GetProfile(ctx context.Context, req *userv1.GetProfileRequest) (*userv1.GetProfileResponse, error) {
	user, err := h.users.Get(ctx, req.GetId())
	if err != nil {
		return nil, mapError(err)
	}
	return &userv1.GetProfileResponse{Id: user.ID, Name: user.Name}, nil
}
```

## Moving existing code

- Move the repository call or `Within` block into an application method
  and call that method from the handler.
- Reads that only fetch data go to a query in `application/query`.
