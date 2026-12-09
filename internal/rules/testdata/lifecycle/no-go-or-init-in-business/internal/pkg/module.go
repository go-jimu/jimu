package pkg

func modules() []Runtime {
	return []Runtime{
		{Name: "eventbus"},   // global `internal/pkg registers runtime name "eventbus", also registered at internal/pkg/outbox/outbox.go:\d+\. Two runtimes share a name`
		{Name: "connectrpc"}, // allowed
	}
}
