# Application depends on the Transactor port

Application services take `transaction.Transactor`, the one-method port
from components. The module provides the `*transaction.Manager` as that
interface, so a unit test passes a stub that runs the callback, and the
application layer stays independent of how transactions are driven.

## Example

```go
type Application struct {
	transactor transaction.Transactor
	repository domain.Repository
	dispatcher event.Dispatcher
}

func NewApplication(tx transaction.Transactor, repo domain.Repository, d event.Dispatcher) *Application {
	return &Application{transactor: tx, repository: repo, dispatcher: d}
}

func (a *Application) ChangePassword(ctx context.Context, cmd ChangePassword) error {
	user, err := a.repository.Get(ctx, cmd.UserID)
	if err != nil {
		return err
	}
	if err = user.ChangePassword(cmd.CurrentPassword, cmd.NewPassword); err != nil {
		return err
	}
	return a.transactor.Within(ctx, func(ctx context.Context) error {
		if err := a.repository.Save(ctx, user); err != nil {
			return err
		}
		return a.dispatcher.DispatchAll(ctx, user.Events.Drain())
	})
}
```

## Moving existing code

- Change fields and constructor parameters of type `*transaction.Manager`
  to `transaction.Transactor`.
- If fx only provides `*transaction.Manager`, add
  `fx.Provide(fx.Annotate(..., fx.As(new(transaction.Transactor))))` in
  `internal/pkg/database`, where the skeleton already does this.
