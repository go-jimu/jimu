package messagehandler

import (
	_ "github.com/go-jimu/components/message" // allowed
	_ "github.com/twmb/franz-go/pkg/kgo"      // want "the contract between them is missing"
	_ "net/http"                              // allowed
)
