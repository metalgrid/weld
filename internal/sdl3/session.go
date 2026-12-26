package sdl3

import (
	"errors"
	"fmt"
	"sync"
	"sync/atomic"

	"github.com/jupiterrider/purego-sdl3/sdl"
	"github.com/jupiterrider/purego-sdl3/ttf"
)

// SDL_Quit is process-wide; only one Session may own it at a time.
var sessionInUse atomic.Bool

// SDL does not reclaim registered user event types on quit. Reuse the type,
// not the queue: every Session starts with a new queue and its own wake lock.
var registerWakeEvent = sync.OnceValue(func() sdl.EventType {
	return sdl.EventType(sdl.RegisterEvents(1))
})

// Session owns SDL video and its global event queue. Except for Wake, use it
// serially on the SDL main thread with the caller locked to that thread.
// A Session must not be copied.
type Session struct {
	platforms  map[sdl.WindowID]*Platform
	standalone bool
	ttfReady   bool // One reference held until all window text resources are closed.

	wakeMu    sync.Mutex // Protects wakeEvent and each child's wakeEnabled.
	wakeEvent sdl.EventType
}

// OpenSession initializes SDL video. It requires exclusive use of SDL and
// stays open even when there are no windows. Call Close on the same thread.
func OpenSession() (*Session, error) {
	if !sessionInUse.CompareAndSwap(false, true) {
		return nil, errors.New("sdl3: a Session already owns SDL")
	}
	if !sdl.Init(sdl.InitVideo) {
		err := fmt.Errorf("sdl3: initialize video: %w", errors.New(sdl.GetError()))
		sdl.Quit()
		sessionInUse.Store(false)
		return nil, err
	}
	wakeEvent := registerWakeEvent()
	if wakeEvent == 0 {
		sdl.Quit()
		sessionInUse.Store(false)
		return nil, errors.New("sdl3: allocate wake event type")
	}
	return &Session{platforms: make(map[sdl.WindowID]*Platform), wakeEvent: wakeEvent}, nil
}

// NewPlatform opens one window. A failed open does not close the Session or
// any existing windows. Only BackendAuto falls back to the SDL renderer.
func (s *Session) NewPlatform(title string, width, height int32, backend Backend) (*Platform, error) {
	if s.wakeEvent == 0 {
		return nil, errors.New("sdl3: Session is closed")
	}
	if err := backend.validate(); err != nil {
		return nil, err
	}
	return s.newPlatform(title, width, height, backend)
}

// Close disables all wakes, closes any remaining windows, and shuts down
// SDL. Closing an already closed Session has no effect.
func (s *Session) Close() error {
	s.wakeMu.Lock()
	if s.wakeEvent == 0 {
		s.wakeMu.Unlock()
		return nil
	}
	s.wakeEvent = 0
	s.wakeMu.Unlock()

	var err error
	for _, p := range s.platforms {
		err = errors.Join(err, p.closeWindow())
	}
	s.platforms = nil
	if s.ttfReady {
		ttf.Quit()
		s.ttfReady = false
	}
	sdl.Quit()
	sessionInUse.Store(false)
	return err
}

func (s *Session) ensureTTF() error {
	if !s.ttfReady {
		if !ttf.Init() {
			return fmt.Errorf("sdl3: initialize SDL_ttf: %w", errors.New(sdl.GetError()))
		}
		s.ttfReady = true
	}
	return nil
}
