package cache

var registry = map[string]int{}

func init() { // want `internal/pkg/runtime/cache declares func init`
	registry["a"] = 1
}
