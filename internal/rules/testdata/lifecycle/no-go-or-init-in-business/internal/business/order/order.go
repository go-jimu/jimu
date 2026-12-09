package order

import "sync"

var once sync.Once

func init() { // want `internal/business/order declares func init\. The context sets itself up at import time.*provide it from order\.go`
	once.Do(func() {})
}

func start(work func()) {
	go work() // want `internal/business/order starts a goroutine\. Business code runs background work of its own`
}

func run(work func()) {
	work() // allowed
}
