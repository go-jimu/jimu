package application

import (
	_ "database/sql"                                       // want "let internal/pkg/runtime or infrastructure supply the adapter"
	_ "github.com/go-jimu/components/event/outbox"         // allowed
	_ "github.com/go-jimu/components/event/outbox/publish" // want "bind its translation with publish.Bind"
	_ "github.com/go-jimu/components/message"              // want "the domain event behind them is missing"
	_ "github.com/go-jimu/components/message/inbox"        // allowed
	_ "github.com/go-jimu/components/task"                 // allowed
	_ "github.com/go-jimu/components/transaction"          // allowed
	_ "github.com/go-jimu/contrib/transaction/xorm"        // want "the contract between them is missing"
	_ "github.com/go-sql-driver/mysql"                     // allowed: arch/provider-placement reports a blank driver import
	_ "github.com/hibiken/asynq"                           // want "let a runtime module in internal/pkg/runtime supply the adapter"
	_ "net/http"                                           // want "Port adapter in infrastructure that makes the HTTP call"
)
