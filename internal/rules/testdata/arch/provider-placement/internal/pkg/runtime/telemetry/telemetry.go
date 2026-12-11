package telemetry

import (
	_ "connectrpc.com/connect/v2"        // allowed: interceptors and server composition live in internal/pkg/runtime
	_ "github.com/go-sql-driver/mysql"   // want "A database driver registers itself outside internal/pkg/runtime/database"
	_ "github.com/hibiken/asynq"         // allowed: internal/pkg/runtime adapts the task queue
	_ "github.com/twmb/franz-go/pkg/kgo" // allowed: internal/pkg/runtime adapts Kafka
	_ "xorm.io/xorm"                     // allowed
)
