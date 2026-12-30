package weld

import "github.com/metalgrid/weld/internal/picker"

var (
	// ErrPickerBusy means this window already has a pending picker.
	ErrPickerBusy = picker.ErrBusy
	// ErrPickerCancelled means the user dismissed the picker without a selection.
	ErrPickerCancelled = picker.ErrCancelled
	// ErrPickerUnavailable means the service or a native parent is unavailable.
	ErrPickerUnavailable = picker.ErrUnavailable
)

// PickFile requests one local file. It returns an admission error or nil.
// After admission, done runs on the UI thread with a path or an error.
// Closing the window cancels unstarted callbacks. Weld never opens the file.
// Only one file or directory picker can be pending per window.
func (w *Window) PickFile(done func(path string, err error)) error {
	if w.handle == nil {
		return ErrWindowClosed
	}
	return w.handle.Pick(false, done)
}

// PickDirectory requests one local directory with the same rules as PickFile.
func (w *Window) PickDirectory(done func(path string, err error)) error {
	if w.handle == nil {
		return ErrWindowClosed
	}
	return w.handle.Pick(true, done)
}
