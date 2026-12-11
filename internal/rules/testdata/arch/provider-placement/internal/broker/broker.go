// Package broker sits outside internal/business, internal/pkg/runtime and cmd.
package broker

import (
	_ "github.com/hibiken/asynq"         // want "The task queue is reached outside internal/pkg/runtime"
	_ "github.com/twmb/franz-go/pkg/kgo" // want "Kafka is reached outside internal/pkg/runtime"
	_ "go.uber.org/fx"                   // want "Code outside the composition root wires itself"
	_ "xorm.io/xorm"                     // want "A storage client is used outside the repositories and runtime modules that adapt it"
)
