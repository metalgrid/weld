package weld

import (
	"errors"
	"strings"
	"unicode/utf8"

	"github.com/metalgrid/weld/internal/notify"
	"github.com/metalgrid/weld/internal/window"
)

// Notification describes a plain-text desktop notification. Only Title is
// required. Callbacks run on the owner's UI thread, not on the service worker.
type Notification struct {
	// Title is nonblank UTF-8 text of at most 256 bytes without NUL or newlines.
	Title string
	// Message is optional UTF-8 text of at most 16384 bytes without NUL.
	Message string
	// Actions contains at most eight labeled actions.
	Actions []NotificationAction
	// OnEvent receives acceptance and terminal service results when non-nil.
	OnEvent func(NotificationEvent)
}

// NotificationAction adds a labeled button. Weld runs at most one action
// per accepted version of a notification.
type NotificationAction struct {
	// Label follows the same text rules as Notification.Title.
	Label string
	// Execute is required and runs on the owner's UI thread.
	Execute func()
}

// NotificationEvent reports service acceptance or a terminal result.
// Err is non-nil only for NotificationFailed.
type NotificationEvent struct {
	// Status identifies the service response.
	Status NotificationStatus
	// Err describes a failure; it is nil for other statuses.
	Err error
}

// NotificationStatus describes the service response, not screen visibility.
type NotificationStatus uint8

const (
	// NotificationAccepted means the service accepted the notification.
	NotificationAccepted NotificationStatus = iota
	// NotificationClosed means the service closed the notification.
	NotificationClosed
	// NotificationFailed means the service request failed; see NotificationEvent.Err.
	NotificationFailed
)

var (
	// ErrNotificationUnavailable indicates a missing or disconnected service.
	ErrNotificationUnavailable = notify.ErrUnavailable
	// ErrNotificationUnsupported indicates missing body or action support.
	ErrNotificationUnsupported = notify.ErrUnsupported
	// ErrNotificationTimeout indicates a service request timeout.
	ErrNotificationTimeout = notify.ErrTimeout
	// ErrNotificationBusy means the service has not yet accepted the request.
	ErrNotificationBusy = window.ErrNotificationBusy
	// ErrNotificationExpired indicates a closed, failed or dismissed handle.
	ErrNotificationExpired = window.ErrNotificationExpired
	// ErrNotificationLimit indicates that all 32 notification slots are in use.
	ErrNotificationLimit = window.ErrNotificationLimit
)

// NotificationHandle tracks one notification. Its methods accept calls
// from any goroutine. It cannot extend the lifetime of its owner.
type NotificationHandle struct{ handle *window.Notification }

// Notify queues a notification until the window closes. A nil error means
// admission only. Use OnEvent for asynchronous results. Call from any goroutine.
func (w *Window) Notify(n Notification) (*NotificationHandle, error) {
	if w.handle == nil {
		return nil, ErrWindowClosed
	}
	return n.start(w.handle.Notify)
}

// Notify queues an application notification from any goroutine. No tray or
// window is required. The application must still be running.
func (app *Application) Notify(n Notification) (*NotificationHandle, error) {
	if app.handle == nil {
		return nil, ErrWindowClosed
	}
	return n.start(app.handle.Notify)
}

func (n Notification) start(send func(window.NotificationOptions) (*window.Notification, error)) (*NotificationHandle, error) {
	o, err := n.snapshot()
	if err != nil {
		return nil, err
	}
	h, err := send(o)
	if err != nil {
		return nil, err
	}
	return &NotificationHandle{handle: h}, nil
}

// Replace queues a new version after acceptance. An immediate error leaves
// the previous version intact. An asynchronous failure ends the handle.
func (h *NotificationHandle) Replace(n Notification) error {
	if h == nil || h.handle == nil {
		return ErrNotificationExpired
	}
	o, err := n.snapshot()
	if err != nil {
		return err
	}
	return h.handle.Replace(o)
}

// Dismiss cancels pending work and requests withdrawal of any known ID.
// A pending send can reach the desktop before its ID becomes available.
func (h *NotificationHandle) Dismiss() error {
	if h == nil || h.handle == nil {
		return ErrNotificationExpired
	}
	return h.handle.Dismiss()
}

func (n Notification) snapshot() (window.NotificationOptions, error) {
	var o window.NotificationOptions
	if !validDesktopText(n.Title) || len(n.Message) > 16384 || !utf8.ValidString(n.Message) || strings.ContainsRune(n.Message, 0) || len(n.Actions) > 8 {
		return o, errors.New("weld: invalid notification text or action count")
	}
	r := notify.Request{Title: n.Title, Message: n.Message}
	actions := make([]func(), len(n.Actions))
	for i, a := range n.Actions {
		if !validDesktopText(a.Label) || a.Execute == nil {
			return o, errors.New("weld: invalid notification action")
		}
		r.Labels = append(r.Labels, a.Label)
		actions[i] = a.Execute
	}
	onEvent := n.OnEvent
	o.Request = r
	o.Receive = func(e notify.Event) {
		if e.Kind == notify.Action {
			actions[e.Index]()
			return
		}
		if onEvent == nil {
			return
		}
		status := NotificationAccepted
		switch e.Kind {
		case notify.Closed:
			status = NotificationClosed
		case notify.Failed:
			status = NotificationFailed
		}
		onEvent(NotificationEvent{Status: status, Err: e.Err})
	}
	return o, nil
}
