package sdl3

import (
	"errors"

	"github.com/metalgrid/weld/ui"
)

type textInputSession struct {
	current ui.TextInputIntent
	start   func(ui.TextInputMode) error
	clear   func() error
	stop    func() error
	discard func()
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
