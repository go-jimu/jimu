package infrastructure

import (
	_ "github.com/hibiken/asynq"         // want "The task queue is reached outside internal/pkg/runtime,"
	redis "github.com/redis/go-redis/v9" // allowed: a cache client in infrastructure
)

const _ = redis.Stub
