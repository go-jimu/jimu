// Package audit records who did what.
package audit

import (
	_ "log/slog" // want `internal/pkg/audit imports log/slog \(standard logging\)\. Code every layer imports reaches a provider or the runtime's tools`
	_ "net/http" // want `internal/pkg/audit imports net/http \(net/http\)\. Code every layer imports reaches a provider or the runtime's tools`

	_ "example.com/svc/gen/order/private/v1"      // want "Code every layer imports depends on a context, the runtime or a contract"
	_ "example.com/svc/internal/business/order"   // want "Code every layer imports depends on a context, the runtime or a contract"
	_ "example.com/svc/internal/jimu/database"    // want "Code every layer imports depends on a context, the runtime or a contract"
	_ "example.com/svc/internal/pkg/clock"        // allowed: its own packages
	_ "github.com/go-jimu/components/transaction" // want `Code every layer imports reaches a provider or the runtime's tools`
	_ "github.com/go-sql-driver/mysql"            // want `Move the package into internal/jimu, where the runtime adapts providers`
	_ "go.uber.org/fx"                            // want `internal/pkg/audit imports go.uber.org/fx \(dependency injection\)\. Code every layer imports reaches a provider`
	_ "xorm.io/xorm"                              // want `Move the package into internal/jimu, where the runtime adapts providers`
)
