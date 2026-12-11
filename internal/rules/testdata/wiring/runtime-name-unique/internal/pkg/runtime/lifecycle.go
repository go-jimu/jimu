package runtime

// Runtime is one component Lifecycle runs.
type Runtime struct {
	Name string
}

// Contribute provides the Runtime constructor returns.
func Contribute(constructor any) {}

// Background adapts a runner into a Runtime.
func Background(name string) Runtime {
	return Runtime{Name: name} // allowed: Background forwards its caller's name
}
