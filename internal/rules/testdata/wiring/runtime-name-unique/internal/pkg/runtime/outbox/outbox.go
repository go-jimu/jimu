package outbox

import (
	"fmt"

	"example.com/svc/internal/pkg/runtime"
)

func runtimes(shard int) []runtime.Runtime {
	return []runtime.Runtime{
		runtime.Background("eventbus"),              // global `internal/pkg/runtime/outbox registers runtime name "eventbus", also registered at internal/pkg/runtime/module.go:\d+`
		runtime.Background("outbox"),                // allowed
		{Name: fmt.Sprintf("outbox-%d", shard)}, // want `internal/pkg/runtime/outbox passes a computed runtime name to runtime\.Runtime\.Name\. A computed name can change between runs`
	}
}
