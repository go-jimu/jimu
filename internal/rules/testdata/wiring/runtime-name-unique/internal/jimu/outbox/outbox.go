package outbox

import (
	"fmt"

	"example.com/svc/internal/jimu"
)

func runtimes(shard int) []jimu.Runtime {
	return []jimu.Runtime{
		jimu.Background("eventbus"),              // global `internal/jimu/outbox registers runtime name "eventbus", also registered at internal/jimu/module.go:\d+`
		jimu.Background("outbox"),                // allowed
		{Name: fmt.Sprintf("outbox-%d", shard)}, // want `internal/jimu/outbox passes a computed runtime name to jimu\.Runtime\.Name\. A computed name can change between runs`
	}
}
