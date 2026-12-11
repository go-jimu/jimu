package runtime

func modules() []Runtime {
	return []Runtime{
		{Name: "eventbus"},   // global `internal/pkg/runtime registers runtime name "eventbus", also registered at internal/pkg/runtime/outbox/outbox.go:\d+\. Lifecycle starts and stops runtimes by name`
		{Name: "connectrpc"}, // allowed
	}
}
