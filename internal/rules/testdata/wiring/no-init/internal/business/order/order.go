package order

import "sync"

var once sync.Once

func init() { // want `internal/business/order declares func init\. A go-jimu service builds its state in constructors that fx provides.*Build the state in a constructor`
	once.Do(func() {})
}

// New builds the state the package needs.
func New() *sync.Once { return &once } // allowed
