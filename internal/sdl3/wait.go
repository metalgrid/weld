package sdl3

import (
	"cmp"
	"errors"
	"fmt"
	"math"
	"time"

	"github.com/jupiterrider/purego-sdl3/sdl"
)

// WaitEvent blocks on the SDL main thread until it removes and processes one
// native event for a standalone Platform. An unhandled event returns a zero result.
func (p *Platform) WaitEvent() (EventResult, error) {
	if err := p.requireStandaloneEvents(); err != nil {
		return EventResult{}, err
	}
	raw, err := waitNativeEvent()
	if err != nil {
		return EventResult{}, err
	}
	return p.processEvent(&raw), nil
}

// WaitEvent blocks until the Session consumes and demultiplexes one native event.
func (s *Session) WaitEvent() (SessionEvent, error) {
	if !s.open() {
		return SessionEvent{}, errors.New("sdl3: Session is closed")
	}
	raw, err := waitNativeEvent()
	if err != nil {
		return SessionEvent{}, err
	}
	return s.demuxEvent(&raw), nil
}

func waitNativeEvent() (sdl.Event, error) {
	var raw sdl.Event
	sdl.ClearError()
	if !sdl.WaitEvent(&raw) {
		return sdl.Event{}, fmt.Errorf("sdl3: wait for event: %s", cmp.Or(sdl.GetError(), "no event returned"))
	}
	return raw, nil
}

// WaitEventTimeout removes and processes one native event on the SDL main
// thread for a standalone Platform. It returns false with no error on timeout
// and true for any consumed
// event, even an unhandled one. A zero timeout polls; positive durations round
// up to whole milliseconds. Negative or unrepresentable durations are errors.
func (p *Platform) WaitEventTimeout(timeout time.Duration) (EventResult, bool, error) {
	if err := p.requireStandaloneEvents(); err != nil {
		return EventResult{}, false, err
	}
	raw, ok, err := waitNativeEventTimeout(timeout)
	if err != nil || !ok {
		return EventResult{}, false, err
	}
	return p.processEvent(&raw), true, nil
}

// WaitEventTimeout consumes and demultiplexes one native event. It returns
// false with no error on timeout and true for every consumed event.
func (s *Session) WaitEventTimeout(timeout time.Duration) (SessionEvent, bool, error) {
	if !s.open() {
		return SessionEvent{}, false, errors.New("sdl3: Session is closed")
	}
	raw, ok, err := waitNativeEventTimeout(timeout)
	if err != nil || !ok {
		return SessionEvent{}, false, err
	}
	return s.demuxEvent(&raw), true, nil
}

func waitNativeEventTimeout(timeout time.Duration) (sdl.Event, bool, error) {
	if timeout < 0 || timeout > math.MaxInt32*time.Millisecond {
		return sdl.Event{}, false, fmt.Errorf("sdl3: event timeout out of range: %s", timeout)
	}
	// Video initialization also initializes events. Check liveness separately:
	// SDL reports a timeout with false, even when its error string is nonempty.
	if sdl.GetCurrentVideoDriver() == "" {
		return sdl.Event{}, false, errors.New("sdl3: wait for event with timeout: video subsystem is not initialized")
	}
	ms := (timeout + time.Millisecond - 1) / time.Millisecond
	var raw sdl.Event
	if !sdl.WaitEventTimeout(&raw, int32(ms)) {
		return sdl.Event{}, false, nil
	}
	return raw, true, nil
}

func (s *Session) open() bool {
	s.wakeMu.Lock()
	defer s.wakeMu.Unlock()
	return s.wakeEvent != 0
}

func (p *Platform) requireStandaloneEvents() error {
	if p.window == nil {
		return errors.New("sdl3: Platform is closed")
	}
	if !p.session.standalone {
		return errors.New("sdl3: a shared Platform cannot consume the session event queue")
	}
	return nil
}
