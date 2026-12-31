package weld

import "github.com/metalgrid/weld/internal/window"

// CloseDecision tells Weld how to handle a close request.
type CloseDecision uint8

const (
	// CloseAccept approves closure. A native Quit requires all windows to agree.
	CloseAccept CloseDecision = iota
	// CloseVeto keeps the window open and cancels any current native Quit.
	CloseVeto
	// CloseDefer keeps the window interactive until the application calls Resolve.
	CloseDefer
)

// CloseSource identifies the event that started a request.
type CloseSource uint8

const (
	// CloseNative identifies a window manager close request.
	CloseNative CloseSource = iota
	// CloseExplicit identifies Window.RequestClose.
	CloseExplicit
	// CloseQuit identifies a native application quit request.
	CloseQuit
)

// ErrCloseRequestExpired reports a duplicate reply, a cancelled vote or a closed window.
var ErrCloseRequestExpired = window.ErrCloseRequestExpired

// CloseRequest identifies one opening of the close handler. Treat its fields
// as read-only. A later native Quit can reuse an existing request.
type CloseRequest struct {
	// Window is the window whose close was requested.
	Window *Window
	// Source identifies the original event, even if a later quit joins it.
	Source  CloseSource
	request *window.CloseRequest
}

// Resolve queues a deferred decision from any goroutine. Pass true to accept
// or false to veto. Only the first reply counts. Retry a failed wake.
// A reply has no effect unless the handler returns CloseDefer.
func (r *CloseRequest) Resolve(accept bool) error {
	if r == nil || r.request == nil {
		return ErrCloseRequestExpired
	}
	return r.request.Resolve(accept)
}

// RequestClose asks the window thread to run the close handler. A nil
// result means the request was queued or joined an existing request.
// Use Close instead to bypass the handler.
func (w *Window) RequestClose() error {
	if w.handle == nil {
		return ErrWindowClosed
	}
	return w.handle.RequestClose()
}

func (o Options) bindWindow(h *window.Handle, backend string, fallback error) *Window {
	w := &Window{handle: h, backend: Backend(backend), fallback: fallback}
	if fn := o.OnCloseRequest; fn != nil {
		h.OnCloseRequest(func(r *window.CloseRequest) window.CloseDecision {
			return window.CloseDecision(fn(&CloseRequest{Window: w, Source: CloseSource(r.Source), request: r}))
		})
	}
	return w
}
