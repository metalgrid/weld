// Package picker implements the native file chooser transport. It does not own
// window state, parent handles, or UI-thread callback dispatch.
package picker

import "errors"

var (
	// ErrCancelled means the user or the caller cancelled the request.
	ErrCancelled = errors.New("picker: cancelled")
	// ErrUnavailable means the platform or portal could not complete the request.
	ErrUnavailable = errors.New("picker: unavailable")
	// ErrBusy is used by window admission when that window already has a picker.
	ErrBusy = errors.New("picker: busy")
)
