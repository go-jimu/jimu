package order

import "sync"

var once sync.Once

func init() { // want `internal/business/order declares func init\. A context sets up state in constructors.*provide it from order\.go`
	once.Do(func() {})
}

func start(work func()) {
	go work() // want `internal/business/order starts a goroutine\. Background work runs as a runtime contributed through pkg\.Contribute`
}

func run(work func()) {
	work() // allowed
}
