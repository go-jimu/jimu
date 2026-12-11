// Command server runs the service.
package main

import (
	"example.com/svc/internal/business/notification"
	"example.com/svc/internal/pkg/runtime/cache"
	"example.com/svc/internal/pkg/runtime/messagebus"
	"example.com/svc/internal/pkg/runtime/metrics"
	"example.com/svc/internal/pkg/runtime/outbox"
	"example.com/svc/internal/pkg/runtime/task"
	"github.com/go-jimu/components/logging"
	"go.uber.org/fx"

	_ "example.com/svc/internal/business/notification/transport/messagehandler"
)

// Option holds each component's configuration section.
type Option struct {
	fx.Out
	Logger logging.Options            `yaml:"logger"` // allowed
	Outbox outbox.Config              `yaml:"outbox"` // allowed
	Kafka  messagebus.Option          `json:"kafka" yaml:"kafka,omitempty"`
	Task   task.Config                `yaml:"task"`    // want "Option field Task has type task.Config, which has no value-receiver Validate\\(\\) error"
	Store  notification.StorageConfig `yaml:"storage"` // want "Option field Store has type notification.StorageConfig, an alias of Config in example.com/svc/internal/business/notification/infrastructure/storage, which has no value-receiver Validate\\(\\) error. .* Add func \\(c Config\\) Validate\\(\\) error to example.com/svc/internal/business/notification/infrastructure/storage that"
	Cache  cache.Config               `yaml:"cache"`   // want "Option field Cache reads section cache, which configs/server/defaults.yml lacks"
}

var modules = []any{
	outbox.Module,     // allowed
	messagebus.Module, // allowed
	task.Module,
	metrics.Module, // want "metrics.Module runs in cmd/server and Option has no field of a type from example.com/svc/internal/pkg/runtime/metrics"
}

func main() {}
