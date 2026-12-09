package pkg

func modules() []Runtime {
	return []Runtime{
		{Name: "eventbus"},   // global `internal/pkg registers runtime name "eventbus", also registered at internal/pkg/outbox/outbox.go:\d+\. Each runtime contributed to pkg\.Lifecycle has a unique name`
		{Name: "connectrpc"}, // allowed
	}
}
