package tray

import "context"

// Run serves one registration until cancellation. The caller owns its goroutine.
func Run(ctx context.Context, initial *Config, updates <-chan *Config, host func(bool), send func(Action) bool) {
	run(ctx, initial, updates, host, send)
}
