// Package infrastructure stores orders.
package infrastructure

type orderDO struct {
	ID    string
	Lines []string
	Tags  map[string]string
}
