package messagebus

import (
	_ "github.com/go-jimu/contrib/message/kafka" // allowed
	_ "github.com/twmb/franz-go/pkg/kgo"         // allowed
	_ "go.uber.org/fx"                           // allowed
)
