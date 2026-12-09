# Configuration, modules and topics agree

The entry's `Option` struct (`cmd/<entry>/main.go`) has one field per
section of `configs/<entry>/defaults.yml` and one section per field, keyed
by the field's `yaml` tag. Each capability module the entry runs
(`<pkg>.Module` from `internal/pkg/<pkg>`) has its configuration type in
`Option`, and every such type from the service has a value-receiver
`Validate() error`, which the skeleton's `main_test.go` calls on every
section. A setting therefore always reaches the code that reads it and is
checked at start.

Every Integration Message kind a message handler consumes
(`func(ctx, message.Message, *<contract>.<Message>) error`, bound with
`message.Bind`) is listed in `kafka.topics`, because the Kafka consumer
subscribes to exactly those topics. The kind is the proto package of the
contract plus the message name, such as `user.integration.v1.UserRegisteredV1`.

## Example

```go
type Option struct {
	fx.Out
	Outbox outbox.Config     `json:"outbox" toml:"outbox" yaml:"outbox"`
	Kafka  messagebus.Option `json:"kafka" toml:"kafka" yaml:"kafka"`
}

func (c Config) Validate() error {
	if c.Lease <= 0 {
		return oops.Errorf("outbox.lease must be positive")
	}
	return nil
}
```

```yaml
kafka:
  topics:
    - user.integration.v1.UserRegisteredV1
```

## Moving existing code

- A field without a section: add the section with the shipped defaults.
- A section without a field: add the field to `Option`, or delete the
  section when nothing reads it.
- A configuration type without `Validate() error`: add one with a value
  receiver that checks ranges and required values.
- A consumed kind missing from `kafka.topics`: add it; the topic name is the
  kind.
