package sdl3

import (
	"errors"
	"fmt"
	"math"
	"runtime"
	"sync"
	"unsafe"

	"github.com/jupiterrider/purego-sdl3/sdl"
	"github.com/metalgrid/weld/ui"
)

type textInputSession struct {
	current ui.TextInputIntent
	start   func(ui.TextInputMode) error
	clear   func() error
	stop    func() error
	discard func()
	setArea func(*sdl.Rect, int32) error
	areaSet bool // A native set was attempted and a clear has not succeeded since.
}

// SetTextInput synchronizes the SDL session with the router's intent. The
// native session is suspended while the window has no keyboard focus.
// Calls after Close are no-ops; Close already cleared the text input state.
func (p *Platform) SetTextInput(want ui.TextInputIntent) error {
	if !p.windowFocused {
		want = ui.TextInputIntent{}
	}
	return p.textInput.sync(want)
}

// SyncTextInputArea publishes geometry for the active text owner after
// SetTextInput and painting. Pass the current frame's paint context, or nil to
// clear the area. An unfocused window or missing owner report clears any area
// previously set by this platform without changing the text session.
// Calls after Close are no-ops; there is no native area left to update.
func (p *Platform) SyncTextInputArea(frame *ui.PaintContext) error {
	s := &p.textInput
	if !p.windowFocused || s.current.Mode == ui.TextInputNone || frame == nil {
		return s.clearArea()
	}
	area, ok := frame.TextInputArea(s.current.Owner)
	if !ok {
		return s.clearArea()
	}

	// SDL takes integer window coordinates, not drawable pixels. Round the
	// edges outward, then express the rounded caret relative to the SDL rect.
	b := area.Bounds
	left, top := math.Floor(float64(b.X)), math.Floor(float64(b.Y))
	right := math.Ceil(float64(b.X) + float64(b.Width))
	bottom := math.Ceil(float64(b.Y) + float64(b.Height))
	width, height := right-left, bottom-top
	if left < math.MinInt32 || top < math.MinInt32 || right > math.MaxInt32 || bottom > math.MaxInt32 ||
		width > math.MaxInt32 || height > math.MaxInt32 {
		return errors.Join(errors.New("sdl3: text input area exceeds SDL coordinate range"), s.clearArea())
	}
	rect := sdl.Rect{X: int32(left), Y: int32(top), W: int32(width), H: int32(height)}
	cursor := min(max(math.Round(float64(area.Cursor))-left, 0), width)
	if s.setArea == nil {
		s.setArea = p.setNativeTextInputArea
	}
	s.areaSet = true
	if err := s.setArea(&rect, int32(cursor)); err != nil {
		return errors.Join(err, s.clearArea())
	}
	return nil
}

func (s *textInputSession) clearArea() error {
	if !s.areaSet {
		return nil
	}
	if err := s.setArea(nil, 0); err != nil {
		return err
	}
	s.areaSet = false
	return nil
}

func (p *Platform) setNativeTextInputArea(rect *sdl.Rect, cursor int32) error {
	if !sdl.SetTextInputArea(p.window, rect, cursor) {
		return fmt.Errorf("sdl3: set text input area: %w", errors.New(sdl.GetError()))
	}
	return nil
}

func (s *textInputSession) sync(want ui.TextInputIntent) error {
	if want == s.current && want.Mode != ui.TextInputNone {
		return nil
	}
	if want != (ui.TextInputIntent{}) &&
		(want.Owner == "" || want.Mode != ui.TextInputText && want.Mode != ui.TextInputPassword) {
		return errors.New("sdl3: invalid text input intent")
	}
	areaErr := s.clearArea()
	if want == s.current {
		return areaErr
	}
	if s.current.Mode != ui.TextInputNone {
		err := errors.Join(areaErr, s.clear())
		if want.Mode != s.current.Mode {
			stopErr := s.stop()
			if stopErr == nil {
				s.current = ui.TextInputIntent{}
			}
			err = errors.Join(err, stopErr)
		}
		// SDL text events carry a window, not a widget. Anything still
		// queued from the previous session must not reach the next owner.
		s.discard()
		if err != nil {
			return err
		}
	} else {
		if areaErr != nil {
			return areaErr
		}
		// Drop anything queued while there was no owner, before starting.
		s.discard()
	}
	if want.Mode != ui.TextInputNone && s.current.Mode == ui.TextInputNone {
		if err := s.start(want.Mode); err != nil {
			return err
		}
	}
	s.current = want
	return nil
}

func (p *Platform) startTextInput(mode ui.TextInputMode) error {
	if mode == ui.TextInputText {
		if !sdl.StartTextInput(p.window) {
			return fmt.Errorf("sdl3: start text input: %w", errors.New(sdl.GetError()))
		}
		return nil
	}

	props := sdl.CreateProperties()
	if props == 0 {
		return fmt.Errorf("sdl3: create password text input properties: %w", errors.New(sdl.GetError()))
	}
	defer sdl.DestroyProperties(props)
	if !sdl.SetNumberProperty(props, sdl.PropTextInputTypeNumber, int64(sdl.TextInputTypeTextPasswordHidden)) ||
		!sdl.SetBooleanProperty(props, sdl.PropTextInputAutocorrectBoolean, false) {
		return fmt.Errorf("sdl3: configure password text input: %w", errors.New(sdl.GetError()))
	}
	if !sdl.StartTextInputWithProperties(p.window, props) {
		return fmt.Errorf("sdl3: start password text input: %w", errors.New(sdl.GetError()))
	}
	return nil
}

func (p *Platform) clearComposition() error {
	if !sdl.ClearComposition(p.window) {
		return fmt.Errorf("sdl3: clear text composition: %w", errors.New(sdl.GetError()))
	}
	return nil
}

func (p *Platform) stopTextInput() error {
	if !sdl.StopTextInput(p.window) {
		return fmt.Errorf("sdl3: stop text input: %w", errors.New(sdl.GetError()))
	}
	return nil
}

// Purego never releases callback slots, so reuse one filter for all windows.
var textEventFilter = sync.OnceValue(func() sdl.EventFilter {
	return sdl.NewEventFilter(func(userdata unsafe.Pointer, event *sdl.Event) bool {
		windowID := *(*sdl.WindowID)(userdata)
		switch event.Type() {
		case sdl.EventTextEditing:
			return event.Edit().WindowID != windowID
		case sdl.EventTextInput:
			return event.Text().WindowID != windowID
		default:
			return true
		}
	})
})

func (p *Platform) discardTextEvents() {
	// SDL filters the current queue in place and retains neither argument.
	// Pin a copy of the ID only for the duration of this synchronous call.
	windowID := new(p.windowID)
	var pin runtime.Pinner
	pin.Pin(windowID)
	defer pin.Unpin()
	sdl.FilterEvents(textEventFilter(), unsafe.Pointer(windowID))
}
