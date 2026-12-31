package sdl3

import (
	"runtime"
	"sync"
	"unsafe"

	"github.com/jupiterrider/purego-sdl3/sdl"
	"github.com/metalgrid/weld/internal/drag"
	"github.com/metalgrid/weld/internal/editor"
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

// PointerButton identifies one button on an SDL mouse or touch source.
type PointerButton struct {
	Device sdl.MouseID
	Button uint8
}

// EventResult describes one dequeued event without exposing native event types.
// A zero result means the event had no effect, not that the queue was empty.
type EventResult struct {
	Drag                    *drag.Event
	PointerButton           PointerButton
	MouseEntered, MouseLeft bool // Mouse focus changes do not imply a redraw.
	Event                   ui.Event
	NativeQuit              bool // SDL posted a global quit, not a window close request.
	Redraw                  bool
	GeometryChanged         bool // Recheck the logical viewport and drawable dimensions.
	FullscreenChanged       bool // Recheck the native fullscreen state.
	FocusLost               bool // Native keyboard focus was lost, even if no IME session was active.
	CancelPointer           bool // The window became hidden or minimized, even if already restored.
	Wake                    bool
	Shift                   bool       // A Tab or Left Tab keydown with either Shift modifier.
	SuppressKeyboard        bool       // A native key event from another window or while unfocused.
	Modifiers               sdl.Keymod // Key-event modifiers or current modifiers on pointer down.
	Repeat                  bool       // A repeated keydown; always false for keyup and non-key events.
}

// EditorModifiers preserves extension and command modifiers without treating
// layout selectors such as AltGr as a plain Ctrl press.
func (r EventResult) EditorModifiers() editor.Modifiers {
	const plain = sdl.KeymodShift | sdl.KeymodCtrl | sdl.KeymodCaps | sdl.KeymodNum | sdl.KeymodScroll
	return editor.Modifiers{
		Repeat: r.Repeat,
		Shift:  r.Modifiers&sdl.KeymodShift != 0,
		Ctrl:   r.Modifiers&sdl.KeymodCtrl != 0,
		Other:  r.Modifiers & ^plain != 0,
	}
}

// EditorKeys grants clipboard access only for a fresh, exact editor chord.
// The owner must still have keyboard focus when a transfer finishes.
func (r EventResult) EditorKeys(platform any, intent func() ui.TextInputIntent) editor.Modifiers {
	mods := r.EditorModifiers()
	if r.Event.Type != ui.EventKeyDown || r.SuppressKeyboard || mods.Repeat || !mods.ClipboardShortcut(string(r.Event.Key)) {
		return mods
	}
	clipboard, ok := platform.(editor.Clipboard)
	if !ok {
		return mods
	}
	focus, native := platform.(interface{ KeyboardFocused() bool })
	mods.Clipboard = clipboard
	mods.Current = func(owner string) bool {
		if owner == "" || (native && !focus.KeyboardFocused()) {
			return false
		}
		current := intent()
		return string(current.Owner) == owner && (current.Mode == ui.TextInputText || current.Mode == ui.TextInputPassword)
	}
	return mods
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
	if p.window == nil || !p.session.standalone {
		return EventResult{}, false
	}
	raw, ok := pollNativeEvent()
	if !ok {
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

// SessionEvent is one consumed native event routed to its owning Platform.
// Global events have no Target; an unhandled or stale event has no result.
type SessionEvent struct {
	Target *Platform
	Result EventResult
	Quit   bool
	Close  bool
}

// PollEventResult consumes and demultiplexes one pending native event. Unknown
// windows and unhandled events are consumed with a zero SessionEvent.
func (s *Session) PollEventResult() (SessionEvent, bool) {
	if s.wakeEvent == 0 {
		return SessionEvent{}, false
	}
	raw, ok := pollNativeEvent()
	if !ok {
		return SessionEvent{}, false
	}
	return s.demuxEvent(&raw), true
}

func pollNativeEvent() (sdl.Event, bool) {
	var raw sdl.Event
	if !sdl.PollEvent(&raw) {
		return sdl.Event{}, false
	}
	return raw, true
}

func (s *Session) demuxEvent(raw *sdl.Event) SessionEvent {
	if s.transfer != nil {
		s.transfers.retry(postTransfer)
		s.transfer.Drain()
	}
	if s.transfers.typ != 0 && raw.Type() == s.transfers.typ {
		return s.dequeueDrag(raw)
	}
	if s.wakeEvent != 0 && raw.Type() == s.wakeEvent {
		return SessionEvent{Result: EventResult{Wake: true}}
	}
	if raw.Type() == sdl.EventQuit {
		return SessionEvent{Quit: true}
	}
	id, targeted := eventWindowID(raw)
	if !targeted {
		return SessionEvent{}
	}
	p := s.platforms[id]
	if p == nil {
		return SessionEvent{}
	}
	if raw.Type() == sdl.EventWindowCloseRequested {
		return SessionEvent{Target: p, Close: true}
	}
	result := p.processEvent(raw)
	if result == (EventResult{}) {
		return SessionEvent{}
	}
	return SessionEvent{Target: p, Result: result}
}

// One filter handles every window because native callbacks are never released.
var windowEventFilter = sync.OnceValue(func() sdl.EventFilter {
	return sdl.NewEventFilter(func(userdata unsafe.Pointer, event *sdl.Event) bool {
		windowID := *(*sdl.WindowID)(userdata)
		id, targeted := eventWindowID(event)
		return !targeted || id != windowID
	})
})

func (s *Session) discardWindowEvents(windowID sdl.WindowID) {
	// SDL filters the current queue in place and retains neither argument.
	id := new(windowID)
	var pin runtime.Pinner
	pin.Pin(id)
	defer pin.Unpin()
	sdl.FilterEvents(windowEventFilter(), unsafe.Pointer(id))
}

func (p *Platform) processEvent(raw *sdl.Event) EventResult {
	typ := raw.Type()
	if p.session != nil && p.session.standalone && p.session.transfer != nil {
		p.session.transfers.retry(postTransfer)
		p.session.transfer.Drain()
	}
	if p.session != nil && p.session.transfers.typ != 0 && typ == p.session.transfers.typ {
		return p.session.dequeueDrag(raw).Result
	}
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
	case sdl.EventWindowMouseEnter:
		return EventResult{MouseEntered: true}
	case sdl.EventWindowMouseLeave:
		return EventResult{MouseLeft: true}
	case sdl.EventWindowExposed:
		return EventResult{Redraw: true}
	case sdl.EventWindowDisplayScaleChanged:
		// Reapply unchanged artwork so SDL selects the new resolution.
		p.refreshCursor = len(p.customCursors) != 0
		return EventResult{Redraw: true, GeometryChanged: true}
	case sdl.EventWindowEnterFullscreen, sdl.EventWindowLeaveFullscreen:
		return EventResult{Redraw: true, GeometryChanged: true, FullscreenChanged: true}
	case sdl.EventWindowResized, sdl.EventWindowPixelSizeChanged,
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
	result := EventResult{Event: p.translateEvent(raw), NativeQuit: typ == sdl.EventQuit}
	if typ == sdl.EventMouseMotion {
		result.PointerButton.Device = raw.Motion().Which
	}
	if typ == sdl.EventMouseButtonDown || typ == sdl.EventMouseButtonUp {
		button := raw.Button()
		result.PointerButton = PointerButton{Device: button.Which, Button: button.Button}
	}
	if typ == sdl.EventMouseButtonDown && p.window != nil {
		// SDL mouse button events have no modifier field.
		result.Modifiers = sdl.GetModState()
	}
	if typ == sdl.EventKeyDown || typ == sdl.EventKeyUp {
		key := raw.Key()
		result.SuppressKeyboard = key.WindowID != p.windowID || !p.windowFocused
		result.Modifiers = key.Mod
		result.Repeat = typ == sdl.EventKeyDown && key.Repeat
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
