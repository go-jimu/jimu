package jimu

func modules() []Runtime {
	return []Runtime{
		{Name: "eventbus"},   // global `internal/jimu registers runtime name "eventbus", also registered at internal/jimu/outbox/outbox.go:\d+\. Lifecycle starts and stops runtimes by name`
		{Name: "connectrpc"}, // allowed
	}
}
