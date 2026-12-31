//go:build !linux || android

package tray

import "context"

func run(context.Context, *Config, <-chan *Config, func(bool), func(Action) bool) {}
