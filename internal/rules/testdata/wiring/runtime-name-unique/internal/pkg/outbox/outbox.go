package outbox

import (
	"fmt"

	"example.com/svc/internal/pkg"
)

func runtimes(shard int) []pkg.Runtime {
	return []pkg.Runtime{
		pkg.Background("eventbus"),              // global `internal/pkg/outbox registers runtime name "eventbus", also registered at internal/pkg/module.go:\d+`
		pkg.Background("outbox"),                // allowed
		{Name: fmt.Sprintf("outbox-%d", shard)}, // want `internal/pkg/outbox passes a computed runtime name to pkg\.Runtime\.Name\. A computed name can change between runs`
	}
}
