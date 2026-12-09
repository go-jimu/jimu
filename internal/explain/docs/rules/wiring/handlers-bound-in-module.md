# Every provided handler is bound

Every Event Handler, Message Handler, Task Handler and RPC Handler that
`<ctx>.go` provides is also taken by an `fx.Invoke` that passes it to its
registration function: `outbox.Bind`, `message.Bind`, `task.Bind` or the
generated `Register<Service>Handler`. `fx.Provide` only declares a
constructor; Fx builds a value when something asks for it, so the
`fx.Invoke` is what makes the handler receive events, messages, tasks or
requests.

## Example

```go
var Module = fx.Module(
	"business.notification",
	fx.Provide(
		eventhandler.NewWelcomeDeliveryScheduler,
		messagehandler.NewUserRegisteredHandler,
	),
	fx.Invoke(func(relay *outbox.Outbox, scheduler *eventhandler.WelcomeDeliveryScheduler) error {
		return outbox.Bind(relay, scheduler.Name(), scheduler.Handle)
	}),
	fx.Invoke(func(payloads *message.PayloadRegistry, subscriber message.Subscriber, handler *messagehandler.UserRegisteredHandler) error {
		return message.Bind(payloads, subscriber, handler.Handle)
	}),
)
```

## Moving existing code

- A provided handler with no `fx.Invoke`: add one that takes the handler
  type the constructor returns and calls its registration function.
- A handler bound somewhere else (`internal/pkg`, `cmd`): move the binding
  into the context's `<ctx>.go`, so the context owns its subscriptions.
- A handler that is no longer used: delete its constructor from
  `fx.Provide` and the handler itself.
