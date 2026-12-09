package pkg

func modules() []Runtime {
	return []Runtime{
		{Name: "eventbus"},   // global `internal/pkg registers runtime name "eventbus", also registered at internal/pkg/outbox/outbox.go:\d+\. Lifecycle starts and stops runtimes by name`
		{Name: "connectrpc"}, // allowed
	}
}
