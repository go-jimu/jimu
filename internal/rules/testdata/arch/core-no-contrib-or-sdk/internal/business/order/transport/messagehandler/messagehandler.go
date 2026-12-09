package messagehandler

import (
	_ "github.com/go-jimu/components/message" // allowed
	_ "github.com/twmb/franz-go/pkg/kgo"      // want "Application and transport depend on go-jimu component contracts"
	_ "net/http"                              // allowed
)
