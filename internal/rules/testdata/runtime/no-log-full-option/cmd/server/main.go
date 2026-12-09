// Command server runs the service.
package main

import "log/slog"

// Option holds the configuration.
type Option struct {
	Addr string
	DSN  string
}

func main() {
	var option Option
	slog.Info("starting", slog.String("addr", option.Addr)) // allowed
	slog.Info("starting", "option", option)                 // want `the entry logs the whole Option struct`
}
