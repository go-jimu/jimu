// Package cache provides a cache client.
package cache

import "go.uber.org/fx"

// Module provides the cache client.
var Module = fx.Module("internal.cache") // global `internal/pkg/runtime/cache.Module is composed by no entry under cmd\. The runtime module is declared and left out of every entry`
