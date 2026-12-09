package application

import (
	_ "database/sql"                                       // want "let internal/pkg provide the adapter"
	_ "github.com/go-jimu/components/event/outbox"         // allowed
	_ "github.com/go-jimu/components/event/outbox/publish" // want "bind its translation with publish.Bind"
	_ "github.com/go-jimu/components/message"              // want "Application raises domain events"
	_ "github.com/go-jimu/components/message/inbox"        // allowed
	_ "github.com/go-jimu/components/task"                 // allowed
	_ "github.com/go-jimu/components/transaction"          // allowed
	_ "github.com/go-jimu/contrib/transaction/xorm"        // want "Application and transport depend on go-jimu component contracts"
	_ "github.com/hibiken/asynq"                           // want "let internal/pkg provide the adapter"
	_ "net/http"                                           // want "implement the HTTP call in an infrastructure ACL"
)
