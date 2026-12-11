package domain

import (
	_ "database/sql"                                // want "so a port is missing"
	_ "example.com/svc/gen/billing/task/v1"         // allowed: arch/context-isolation reports another context's task contract
	_ "example.com/svc/gen/order/private/v1"        // want "translate the contract into it in transport or a Port adapter in infrastructure"
	_ "example.com/svc/gen/order/task/v1"           // want "Domain speaks a contract's published language"
	_ "example.com/svc/internal/money"              // want "Model the concept as a domain value type"
	_ "example.com/svc/internal/pkg/clients/github" // want "Domain depends on a runtime implementation or another system.s client"
	_ "example.com/svc/internal/pkg/runtime/clock"  // want "Declare a Domain-owned Port named after the authority, with a method for each capability the domain needs, and implement it with the runtime"
	_ "github.com/go-jimu/components/event"         // allowed
	_ "github.com/go-jimu/components/fsm"           // allowed
	_ "github.com/go-jimu/components/transaction"   // want "go-jimu/components runtime"
	_ "github.com/go-jimu/components/validation"    // allowed
	_ "github.com/go-jimu/contrib/transaction/xorm" // want "go-jimu/contrib adapter"
	_ "github.com/samber/oops"                      // allowed
	_ "go.opentelemetry.io/otel/trace"              // want "Record spans and metrics in transport or infrastructure"
	_ "go.uber.org/fx"                              // want "Provide the domain constructors from the context module"
	_ "log/slog"                                    // want "let application or infrastructure log it"
	_ "net/http"                                    // want "internal/business/order/domain imports net/http \\(net/http\\). The domain model describes how a capability is reached instead of what the business needs, so a port is missing: domain expresses business capabilities and rules in its own language. Declare a Domain-owned Port named after the authority, with a method for each capability the domain needs \\(such as a Billing Port with Authorize\\)"
	_ "net/url"                                     // allowed
	_ "time"                                        // allowed
	_ "xorm.io/xorm"                                // want "database driver or ORM"
)
