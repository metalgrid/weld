// Package editor carries private editor input state without changing UI events.
package editor

import "reflect"

// Modifiers describes the modifiers accompanying one event. Other indicates a
// modifier outside the editor's Shift and Control bindings.
type Modifiers struct {
	Shift, Ctrl, Other, Repeat bool
	Clipboard                  Clipboard
	Current                    func(owner string) bool
}

// Keep the embedded Input comparable. Only clipboard presses need a callback.
type clipboardAccess struct {
	clipboard Clipboard
	current   func(string) bool
}

// Input is embedded by the event context and router through a private alias.
// The unexported method keeps access to this channel inside the module.
type Input struct {
	shift, ctrl, other, repeat bool
	access                     *clipboardAccess
	capture                    *CaptureRequest
	contextPress               *ContextPress
}

func (i *Input) editorInput() *Input { return i }

type target interface{ editorInput() *Input }

// SetKeys sets modifiers on a context or queues them for the router's next Route.
func SetKeys(t target, mods Modifiers) {
	i := t.editorInput()
	i.shift, i.ctrl, i.other, i.repeat = mods.Shift, mods.Ctrl, mods.Other, mods.Repeat
	i.access = nil
	if mods.Clipboard != nil && mods.Current != nil {
		i.access = &clipboardAccess{mods.Clipboard, mods.Current}
	}
}

// Keys returns the modifiers for the context's dispatch, or zero for a nil context.
func Keys(t target) Modifiers {
	// Calling a promoted method on a nil outer pointer panics before it can
	// reach Input, so check the sealed receiver before unwrapping it.
	if isNil(t) {
		return Modifiers{}
	}
	i := t.editorInput()
	mods := Modifiers{Shift: i.shift, Ctrl: i.ctrl, Other: i.other, Repeat: i.repeat}
	if i.access != nil {
		mods.Clipboard, mods.Current = i.access.clipboard, i.access.current
	}
	return mods
}

// ExpireClipboard revokes access through copies of the event context.
func ExpireClipboard(t target) {
	if access := t.editorInput().access; access != nil {
		*access = clipboardAccess{}
	}
}

// ContextPress is valid only during the originating secondary press.
type ContextPress struct{ Open func(string) bool }

func SetContextPress(t target, p *ContextPress) { t.editorInput().contextPress = p }
func HasContextPress(t target) bool             { return !isNil(t) && t.editorInput().contextPress != nil }
func OpenContext(t target, id string) bool {
	if isNil(t) {
		return false
	}
	p := t.editorInput().contextPress
	return p != nil && p.Open != nil && p.Open(id)
}

// CaptureRequest holds the options of one routed pointer-down handler.
type CaptureRequest struct {
	// DescendantCurrent checks the enclosing viewport transform for a child drag.
	DescendantCurrent func() bool
	Requested         bool
	Cursor            CaptureCursor // Zero resolves the cursor after the down handler.
	Current           func() bool   // If supplied, a read-only test of gesture lifetime.
}

// Capture requests continued pointer delivery to the current down handler.
// It returns nil outside a routed pointer down.
func Capture(t target) *CaptureRequest {
	if !isNil(t) {
		if request := t.editorInput().capture; request != nil {
			request.Requested = true
			return request
		}
	}
	return nil
}

// GuardChildren invalidates capture if an enclosing document moves.
func GuardChildren(t target, current func() bool) {
	if !isNil(t) {
		if req := t.editorInput().capture; req != nil {
			req.DescendantCurrent = current
		}
	}
}

// SwapCapture scopes capture requests to a single element's handler. A nil
// request disables capture, including during nested non-down dispatch.
func SwapCapture(t target, request *CaptureRequest) *CaptureRequest {
	i := t.editorInput()
	previous := i.capture
	i.capture = request
	return previous
}

func isNil(t target) bool {
	v := reflect.ValueOf(t)
	return !v.IsValid() || (v.Kind() == reflect.Pointer && v.IsNil())
}
