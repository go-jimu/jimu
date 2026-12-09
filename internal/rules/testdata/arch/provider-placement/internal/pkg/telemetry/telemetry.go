package telemetry

import (
	_ "connectrpc.com/connect/v2"        // want "Connect servers live in transport/connectrpc"
	_ "github.com/hibiken/asynq"         // want "Task queue and Redis clients live in internal/pkg/task"
	_ "github.com/twmb/franz-go/pkg/kgo" // want "Kafka clients live in internal/pkg/messagebus"
	_ "xorm.io/xorm"                     // want "Database drivers and ORMs live in infrastructure and internal/pkg/database"
)
