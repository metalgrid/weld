// Package editor carries private editor input state without changing UI events.
package editor

import "reflect"

// Modifiers describes the modifiers accompanying one event. Other indicates a
// modifier outside the editor's Shift and Control bindings.
type Modifiers struct{ Shift, Ctrl, Other bool }

// Input is embedded by the event context and router through a private alias.
// The unexported method keeps access to this channel inside the module.
type Input struct {
	keys    Modifiers
	capture *bool
}

func (i *Input) editorInput() *Input { return i }

type target interface{ editorInput() *Input }

// SetKeys sets modifiers on a context or queues them for the router's next Route.
func SetKeys(t target, mods Modifiers) {
	t.editorInput().keys = mods
}

// Keys returns the modifiers for the context's dispatch, or zero for a nil context.
func Keys(t target) Modifiers {
	// Calling a promoted method on a nil outer pointer panics before it can
	// reach Input, so check the sealed receiver before unwrapping it.
	if isNil(t) {
		return Modifiers{}
	}
	return t.editorInput().keys
}

// Capture requests continued pointer delivery to the current down handler.
// It does nothing outside a routed pointer down.
func Capture(t target) {
	if !isNil(t) {
		if request := t.editorInput().capture; request != nil {
			*request = true
		}
	}
}

// SwapCapture scopes capture requests to a single element's handler. A nil
// request disables capture, including during nested non-down dispatch.
func SwapCapture(t target, request *bool) *bool {
	i := t.editorInput()
	previous := i.capture
	i.capture = request
	return previous
}

func isNil(t target) bool {
	v := reflect.ValueOf(t)
	return !v.IsValid() || (v.Kind() == reflect.Pointer && v.IsNil())
}
