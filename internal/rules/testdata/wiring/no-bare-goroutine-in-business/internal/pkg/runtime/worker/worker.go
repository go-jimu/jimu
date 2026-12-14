package worker

// Start runs a supervised goroutine inside runtime.
func Start() {
	go func() {}() // allowed
}
