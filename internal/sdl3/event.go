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

// PollEvent returns the next platform-neutral SDL event, if one is pending.
func (p *Platform) PollEvent() (ui.Event, bool) {
	var raw sdl.Event
	if !sdl.PollEvent(&raw) {
		return ui.Event{}, false
	}
	intent := p.textInput.current
	switch raw.Type() {
	case sdl.EventWindowFocusGained, sdl.EventWindowFocusLost:
		if raw.Window().WindowID != p.windowID {
			return ui.Event{}, true
		}
		wasFocused := p.windowFocused
		p.windowFocused = raw.Type() == sdl.EventWindowFocusGained
		if wasFocused && !p.windowFocused && intent.Mode == ui.TextInputText {
			// Cancel in the logical editor before the caller syncs and stops
			// native input. The router still knows the actual focus target.
			return ui.Event{Type: ui.EventTextEditing, EditStart: -1, EditLength: -1}, true
		}
		return ui.Event{}, true
	case sdl.EventTextEditing:
		// Do not copy uncommitted password input into application events.
		if !p.windowFocused || intent.Mode != ui.TextInputText || raw.Edit().WindowID != p.windowID {
			return ui.Event{}, true
		}
	case sdl.EventTextInput:
		if !p.windowFocused || intent.Mode == ui.TextInputNone || raw.Text().WindowID != p.windowID {
			return ui.Event{}, true
		}
	}
	// The native session owner can span multiple UI focus targets.
	// Leave targeting to the router, as with other keyboard events.
	return p.translateEvent(&raw), true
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
