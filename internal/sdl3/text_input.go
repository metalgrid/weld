package sdl3

import (
	"errors"
	"fmt"

	"github.com/jupiterrider/purego-sdl3/sdl"
	"github.com/metalgrid/weld/ui"
)

type textInputSession struct {
	current ui.TextInputIntent
	start   func(ui.TextInputMode) error
	clear   func() error
	stop    func() error
	discard func()
}

// SetTextInput synchronizes the SDL session with the router's intent. The
// native session is suspended while the window has no keyboard focus.
func (p *Platform) SetTextInput(want ui.TextInputIntent) error {
	if !p.windowFocused {
		want = ui.TextInputIntent{}
	}
	return p.textInput.sync(want)
}

func (s *textInputSession) sync(want ui.TextInputIntent) error {
	if want == s.current {
		return nil
	}
	if want != (ui.TextInputIntent{}) &&
		(want.Owner == "" || want.Mode != ui.TextInputText && want.Mode != ui.TextInputPassword) {
		return errors.New("sdl3: invalid text input intent")
	}
	if s.current.Mode != ui.TextInputNone {
		err := s.clear()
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

func (p *Platform) discardTextEvents() {
	sdl.FlushEvent(sdl.EventTextEditing)
	sdl.FlushEvent(sdl.EventTextInput)
}
