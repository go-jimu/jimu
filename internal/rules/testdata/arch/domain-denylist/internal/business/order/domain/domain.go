package domain

import (
	_ "database/sql"                                // want "move the call behind a domain port"
	_ "example.com/svc/gen/order/private/v1"        // want "map the contract to domain types"
	_ "example.com/svc/internal/money"              // want "move the value type into domain"
	_ "example.com/svc/internal/pkg/clock"          // want "declare a port in domain"
	_ "github.com/go-jimu/components/event"         // allowed
	_ "github.com/go-jimu/components/fsm"           // allowed
	_ "github.com/go-jimu/components/transaction"   // want "go-jimu/components runtime"
	_ "github.com/go-jimu/components/validation"    // allowed
	_ "github.com/go-jimu/contrib/transaction/xorm" // want "go-jimu/contrib adapter"
	_ "github.com/samber/oops"                      // allowed
	_ "go.opentelemetry.io/otel/trace"              // want "record spans and metrics"
	_ "go.uber.org/fx"                              // want "register the domain constructors"
	_ "log/slog"                                    // want "let application or infrastructure log them"
	_ "net/http"                                    // want "internal/business/order/domain imports net/http \\(net/http\\). Domain imports only its own packages and value libraries; move the call behind a domain port"
	_ "net/url"                                     // allowed
	_ "time"                                        // allowed
	_ "xorm.io/xorm"                                // want "database driver or ORM"
)
