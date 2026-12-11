package messagehandler

import (
	_ "github.com/go-jimu/components/message"    // allowed
	_ "github.com/go-jimu/contrib/message/kafka" // want "the contract between them is missing.*let a runtime module in internal/pkg/runtime supply the adapter"
	_ "github.com/twmb/franz-go/pkg/kgo"         // want "the contract between them is missing.*let a runtime module in internal/pkg/runtime supply the adapter"
	_ "net/http"                                 // allowed
)
