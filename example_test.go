package weld_test

import (
	"errors"
	"fmt"

	"github.com/metalgrid/weld"
)

func ExampleWindow_Post() {
	var window weld.Window // A zero window is closed.
	err := window.Post(func() error { return nil })
	fmt.Println(errors.Is(err, weld.ErrWindowClosed))
	// Output: true
}

func ExampleCloseRequest_Resolve() {
	var request *weld.CloseRequest
	err := request.Resolve(true)
	fmt.Println(errors.Is(err, weld.ErrCloseRequestExpired))
	// Output: true
}

func ExampleShortcutConflictError() {
	err := &weld.ShortcutConflictError{Shortcut: "Ctrl+S", CommandID: "save"}
	fmt.Println(errors.Is(err, weld.ErrShortcutConflict))
	fmt.Println(err.CommandID)
	// Output:
	// true
	// save
}

func ExampleNotificationHandle_Dismiss() {
	var handle *weld.NotificationHandle
	fmt.Println(errors.Is(handle.Dismiss(), weld.ErrNotificationExpired))
	// Output: true
}
