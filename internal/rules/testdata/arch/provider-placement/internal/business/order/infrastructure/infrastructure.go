package infrastructure

import (
	_ "connectrpc.com/connect/v2"        // want "or call it from an ACL in infrastructure \\(<other>_acl.go\\) behind a port"
	_ "github.com/twmb/franz-go/pkg/kgo" // want "Kafka is reached outside internal/pkg/messagebus"
	_ "xorm.io/xorm"                     // allowed
)
