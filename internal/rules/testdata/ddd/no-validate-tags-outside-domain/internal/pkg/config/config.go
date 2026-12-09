package config

// Option is the service configuration.
type Option struct {
	Port int `validate:"min=1"` // want `internal/pkg/config field Option\.Port has a validate tag`
}
