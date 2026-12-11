package telemetry

import (
	_ "connectrpc.com/connect/v2"        // allowed: interceptors and server composition live in internal/jimu
	_ "github.com/go-sql-driver/mysql"   // want "A database driver registers itself outside internal/jimu/database"
	_ "github.com/hibiken/asynq"         // allowed: internal/jimu adapts the task queue
	_ "github.com/twmb/franz-go/pkg/kgo" // allowed: internal/jimu adapts Kafka
	_ "xorm.io/xorm"                     // allowed
)
