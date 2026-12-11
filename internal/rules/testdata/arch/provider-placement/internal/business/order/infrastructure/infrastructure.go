package infrastructure

import (
	_ "connectrpc.com/connect/v2"        // allowed: infrastructure Port adapters call other systems
	_ "github.com/twmb/franz-go/pkg/kgo" // want "Kafka is reached outside internal/pkg/runtime,"
	_ "xorm.io/xorm"                     // allowed
)
