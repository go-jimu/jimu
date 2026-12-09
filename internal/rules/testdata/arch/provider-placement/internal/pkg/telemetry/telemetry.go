package telemetry

import (
	_ "connectrpc.com/connect/v2"        // want "A connect server or client sits outside its adapter"
	_ "github.com/hibiken/asynq"         // want "The task queue is reached outside internal/pkg/task"
	_ "github.com/twmb/franz-go/pkg/kgo" // want "Kafka is reached outside internal/pkg/messagebus"
	_ "xorm.io/xorm"                     // want "persistence is adapted in infrastructure repositories and internal/pkg/database"
)
