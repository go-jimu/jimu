package config

// Option is the service configuration.
type Option struct {
	Port int `validate:"min=1"` // allowed: runtime configuration lies outside internal/business
}
