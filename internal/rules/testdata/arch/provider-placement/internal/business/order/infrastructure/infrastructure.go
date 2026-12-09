package infrastructure

import (
	_ "connectrpc.com/connect/v2"        // want "or the client call into an <other>_acl.go file"
	_ "github.com/twmb/franz-go/pkg/kgo" // want "Kafka clients live in internal/pkg/messagebus"
	_ "xorm.io/xorm"                     // allowed
)
