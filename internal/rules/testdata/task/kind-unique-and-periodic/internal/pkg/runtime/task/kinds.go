package task

import "github.com/go-jimu/components/task"

// Heartbeat is a platform task.
var Heartbeat = task.Definition{Kind: "platform.heartbeat.v1"} // allowed: outside a context any <ctx> prefix names the owner
