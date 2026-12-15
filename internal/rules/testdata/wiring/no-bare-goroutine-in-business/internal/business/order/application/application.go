package application

// Notify spawns an unsupervised goroutine inside a business package.
func Notify() {
	go func() {}() // want `business package starts an unsupervised goroutine with go`
}
