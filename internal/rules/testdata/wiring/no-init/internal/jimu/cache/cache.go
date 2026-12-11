package cache

var registry = map[string]int{}

func init() { // want `internal/jimu/cache declares func init`
	registry["a"] = 1
}
