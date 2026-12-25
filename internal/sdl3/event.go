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
