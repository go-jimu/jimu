# Handlers delegate once

A transport handler (RPC, Message or Task Handler) or an Event Handler
translates its input, calls one Application or Query method, and
translates the result. The use case owns the orchestration, so it runs the
same from every transport and is tested in one place. Calls reached through
the handler package's private helpers count too.

## Example

```go
func (h *Handler) ChangePassword(ctx context.Context, request *userv1.ChangePasswordRequest) (*userv1.ChangePasswordResponse, error) {
	err := h.application.ChangePassword(ctx, application.ChangePassword{
		UserID:          request.GetId(),
		CurrentPassword: request.GetCurrentPassword(),
		NewPassword:     request.GetNewPassword(),
	})
	if err != nil {
		return nil, mapError(err)
	}
	return &userv1.ChangePasswordResponse{}, nil
}
```

## Moving existing code

- The handler runs a command and then a query for the response: return
  what the response needs from the command's use case.
- The handler chains two commands: add one Application method that runs
  both steps, and call it.
