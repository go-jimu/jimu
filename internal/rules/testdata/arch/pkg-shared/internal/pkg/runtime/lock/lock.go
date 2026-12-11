// Package lock provides the locks the process shares.
package lock

import "example.com/svc/internal/pkg/lock"

type redisLock struct{}

func (redisLock) Lock(string) {}

// NewRedis returns a lock Redis keeps.
func NewRedis() (lock.Locker, error) { return redisLock{}, nil } // want `internal/pkg/runtime/lock returns lock.Locker from NewRedis, an interface of internal/pkg\. A shared component's interface is implemented where providers are adapted.*Declare the capability as a Domain-owned or Application Port`

// Local is the lock a test replaces.
var Local = lock.NewLocal // allowed: the runtime provides a shared component's own implementation
