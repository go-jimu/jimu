package order

import "testing"

func TestStart(t *testing.T) {
	done := make(chan struct{})
	go func() { close(done) }() // allowed: tests may start goroutines
	<-done
}
