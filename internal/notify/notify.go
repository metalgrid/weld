// Package notify implements the private notification protocol.
package notify

import (
	"context"
	"errors"
)

// ErrDismiss is the cancellation cause for explicit dismissal. Report
// Closed or Failed in that case. Ordinary cancellation needs no event.
var (
	ErrDismiss     = errors.New("notification: dismissal requested")
	ErrUnavailable = errors.New("notification: service unavailable")
	ErrUnsupported = errors.New("notification: requested capability unsupported")
	ErrTimeout     = errors.New("notification: service timed out")
	ErrFailed      = errors.New("notification: request failed")
)

type Request struct {
	AppID, Title, Message string
	Labels                []string
	Revision              uint64
}

type Kind uint8

const (
	Accepted Kind = iota
	Action
	Closed
	Failed
)

type Event struct {
	Kind     Kind
	Revision uint64
	Index    int // Zero-based action index.
	Err      error
}

// Run owns one server notification. Cancellation retires it and requests
// bounded withdrawal. A terminal event ends the run.
func Run(ctx context.Context, initial Request, updates <-chan Request, emit func(Event)) {
	run(ctx, initial, updates, emit)
}
