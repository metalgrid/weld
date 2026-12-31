//go:build !linux || android

package notify

import "context"

func run(_ context.Context, initial Request, _ <-chan Request, emit func(Event)) {
	emit(Event{Kind: Failed, Revision: initial.Revision, Err: ErrUnavailable})
}
