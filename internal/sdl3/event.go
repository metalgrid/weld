package sdl3

import (
	"github.com/jupiterrider/purego-sdl3/sdl"
	"github.com/metalgrid/weld/ui"
)

func (p *Platform) normalizeKey(name string) ui.Key {
	switch name {
	case "Right":
		return ui.Key("ArrowRight")
	case "Left":
		return ui.Key("ArrowLeft")
	case "Up":
		return ui.Key("ArrowUp")
	case "Down":
		return ui.Key("ArrowDown")
	case "Return":
		return ui.Key("Enter")
	default:
		return ui.Key(name)
	}
}

// EventResult describes one dequeued event without exposing native event types.
// A zero result means the event had no effect, not that the queue was empty.
type EventResult struct {
	Event            ui.Event
	Redraw           bool
	GeometryChanged  bool // Recheck the logical viewport and drawable dimensions.
	FocusLost        bool // Native keyboard focus was lost, even if no IME session was active.
	CancelPointer    bool // The window became hidden or minimized, even if already restored.
	Wake             bool
	Shift            bool // A Tab or Left Tab keydown with either Shift modifier.
	SuppressKeyboard bool // A native key event from another window or while unfocused.
}

// PollEvent returns the next UI event, if a native event was pending. A native
// event with no UI mapping still returns true.
func (p *Platform) PollEvent() (ui.Event, bool) {
	result, ok := p.PollEventResult()
	return result.Event, ok
}

// PollEventResult removes and processes one pending native event without waiting.
// A shared Platform never polls the session-wide native queue.
func (p *Platform) PollEventResult() (EventResult, bool) {
	var raw sdl.Event
	if p.window == nil || !p.session.standalone || !sdl.PollEvent(&raw) {
		return EventResult{}, false
	}
	return p.processEvent(&raw), true
}

// eventWindowID identifies events scoped to a window. Global and unhandled
// events return false so keyboard routing keeps its existing suppression policy.
func eventWindowID(raw *sdl.Event) (sdl.WindowID, bool) {
	typ := raw.Type()
	if typ >= sdl.EventWindowFirst && typ <= sdl.EventWindowLast {
		return raw.Window().WindowID, true
	}
	switch typ {
	case sdl.EventKeyDown, sdl.EventKeyUp:
		return raw.Key().WindowID, true
	case sdl.EventTextEditing:
		return raw.Edit().WindowID, true
	case sdl.EventTextInput:
		return raw.Text().WindowID, true
	case sdl.EventMouseMotion:
		return raw.Motion().WindowID, true
	case sdl.EventMouseButtonDown, sdl.EventMouseButtonUp:
		return raw.Button().WindowID, true
	case sdl.EventMouseWheel:
		return raw.Wheel().WindowID, true
	default:
		return 0, false
	}
}

func (p *Platform) processEvent(raw *sdl.Event) EventResult {
	typ := raw.Type()
	if p.session != nil && p.session.wakeEvent != 0 && typ == p.session.wakeEvent {
		return EventResult{Wake: true}
	}
	if id, targeted := eventWindowID(raw); targeted && id != p.windowID {
		switch typ {
		case sdl.EventKeyDown, sdl.EventKeyUp:
			// Preserve the standalone adapter’s SuppressKeyboard result.
		default:
			return EventResult{}
		}
	}
	intent := p.textInput.current
	switch typ {
	case sdl.EventWindowExposed:
		return EventResult{Redraw: true}
	case sdl.EventWindowResized, sdl.EventWindowPixelSizeChanged, sdl.EventWindowDisplayScaleChanged,
		sdl.EventWindowDisplayChanged, sdl.EventWindowRestored, sdl.EventWindowMaximized, sdl.EventWindowShown:
		return EventResult{Redraw: true, GeometryChanged: true}
	case sdl.EventWindowMinimized, sdl.EventWindowHidden:
		return EventResult{GeometryChanged: true, CancelPointer: true}
	case sdl.EventWindowFocusGained:
		p.windowFocused = true
		return EventResult{Redraw: true}
	case sdl.EventWindowFocusLost:
		wasFocused := p.windowFocused
		p.windowFocused = false
		result := EventResult{Redraw: true, FocusLost: true}
		if wasFocused && intent.Mode == ui.TextInputText {
			// Cancel in the logical editor before the caller syncs and stops
			// native input. The router still knows the actual focus target.
			result.Event = ui.Event{Type: ui.EventTextEditing, EditStart: -1, EditLength: -1}
		}
		return result
	case sdl.EventTextEditing:
		// Do not copy uncommitted password input into application events.
		if !p.windowFocused || intent.Mode != ui.TextInputText || raw.Edit().WindowID != p.windowID {
			return EventResult{}
		}
	case sdl.EventTextInput:
		if !p.windowFocused || intent.Mode == ui.TextInputNone || raw.Text().WindowID != p.windowID {
			return EventResult{}
		}
	}
	// The native session owner can span multiple UI focus targets.
	// Leave targeting to the router, as with other keyboard events.
	result := EventResult{Event: p.translateEvent(raw)}
	if typ == sdl.EventKeyDown || typ == sdl.EventKeyUp {
		key := raw.Key()
		result.SuppressKeyboard = key.WindowID != p.windowID || !p.windowFocused
		result.Shift = typ == sdl.EventKeyDown && key.Mod&sdl.KeymodShift != 0 &&
			(key.Key == sdl.KeycodeTab || key.Key == sdl.KeycodeLeftTab)
	}
	return result
}

func (p *Platform) translateEvent(raw *sdl.Event) ui.Event {
	event := ui.Event{Type: ui.EventNone}
	switch raw.Type() {
	case sdl.EventQuit, sdl.EventWindowCloseRequested:
		event.Type = ui.EventQuit
	case sdl.EventMouseMotion:
		motion := raw.Motion()
		event.Type = ui.EventPointerMove
		event.Pointer = ui.Point{X: motion.X, Y: motion.Y}
	case sdl.EventMouseButtonDown:
		button := raw.Button()
		event.Type = ui.EventPointerDown
		event.Pointer = ui.Point{X: button.X, Y: button.Y}
	case sdl.EventMouseButtonUp:
		button := raw.Button()
		event.Type = ui.EventPointerUp
		event.Pointer = ui.Point{X: button.X, Y: button.Y}
	case sdl.EventKeyDown:
		key := raw.Key()
		event.Type = ui.EventKeyDown
		event.Key = p.normalizeKey(sdl.GetKeyName(key.Key))
	case sdl.EventKeyUp:
		key := raw.Key()
		event.Type = ui.EventKeyUp
		event.Key = p.normalizeKey(sdl.GetKeyName(key.Key))
	case sdl.EventTextEditing:
		edit := raw.Edit()
		event.Type = ui.EventTextEditing
		event.Text = edit.Text() // The binding copies the SDL-owned text.
		event.EditStart = edit.Start
		event.EditLength = edit.Length
	case sdl.EventTextInput:
		text := raw.Text()
		event.Type = ui.EventTextInput
		event.Text = text.Text()
	case sdl.EventMouseWheel:
		wheel := raw.Wheel()
		event.Type = ui.EventMouseWheel
		event.Wheel = ui.Point{X: wheel.X, Y: wheel.Y}
		event.Pointer = ui.Point{X: wheel.MouseX, Y: wheel.MouseY}
	}
	return event
}
