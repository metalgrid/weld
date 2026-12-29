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

// Session owns SDL video, its global event queue, and native cursor handles.
// Except for Wake, use it serially on the SDL main thread with the caller locked to that thread.
// A Session must not be copied.
type Session struct {
	platforms  map[sdl.WindowID]*Platform
	standalone bool
	ttfReady   bool // One reference held until all window text resources are closed.
	gpuDevice  sessionGPUDevice
	gpuError   error // The first terminal failure persists even after device teardown.
	cursors    cursorState

	wakeMu    sync.Mutex // Protects wakeEvent and each child's wakeEnabled.
	wakeEvent sdl.EventType
}

// OpenSession initializes SDL video. It requires exclusive use of SDL and
// stays open even when there are no windows. The caller decides when window
// closure ends the session. Call Close on the same thread.
func OpenSession() (*Session, error) { return openSession(false) }

func openSession(standalone bool) (_ *Session, err error) {
	if !sessionInUse.CompareAndSwap(false, true) {
		return nil, errors.New("sdl3: a Session already owns SDL")
	}
	defer func() {
		if err != nil {
			sdl.Quit()
			sessionInUse.Store(false)
		}
	}()
	if !sdl.Init(sdl.InitVideo) {
		return nil, fmt.Errorf("sdl3: initialize video: %w", errors.New(sdl.GetError()))
	}
	// SDL would otherwise post a global quit for a native close request on
	// the last window, bypassing the shared session caller's close policy.
	if !standalone && !sdl.SetHintWithPriority(sdl.HintQuitOnLastWindowClose, "0", sdl.HintOverride) {
		return nil, errors.New("sdl3: disable automatic quit on last window close")
	}
	wakeEvent := registerWakeEvent()
	if wakeEvent == 0 {
		return nil, errors.New("sdl3: allocate wake event type")
	}
	return &Session{
		platforms: make(map[sdl.WindowID]*Platform), standalone: standalone, wakeEvent: wakeEvent,
		cursors: cursorState{
			mouseFocus:   sdl.GetMouseFocus,
			mouseState:   sdl.GetMouseState,
			create:       sdl.CreateSystemCursor,
			active:       sdl.GetCursor,
			defaultArrow: sdl.GetDefaultCursor,
			set:          sdl.SetCursor,
			destroy:      sdl.DestroyCursor,
		},
	}, nil
}

// NewPlatform opens one window. A failed open does not close the Session or
// any existing windows. Only BackendAuto falls back to the SDL renderer,
// and never for a terminal GPU failure.
// A shared Platform does not consume events; the queue belongs to the Session.
func (s *Session) NewPlatform(title string, width, height int32, backend Backend) (*Platform, error) {
	return s.NewPlatformWithOptions(PlatformOptions{Title: title, Width: width, Height: height, Backend: backend})
}

// NewPlatformWithOptions opens a window in this Session with its own options.
func (s *Session) NewPlatformWithOptions(options PlatformOptions) (*Platform, error) {
	if s.wakeEvent == 0 {
		return nil, errors.New("sdl3: Session is closed")
	}
	if err := options.validate(); err != nil {
		return nil, err
	}
	fonts, err := snapshotFonts(options.Fonts, options.FontBytes)
	if err != nil {
		return nil, err
	}
	options.Fonts = fonts
	return s.newPlatform(options, (*Platform).startGPU)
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
	s.cursors.close()
	sdl.Quit()
	sessionInUse.Store(false)
	return err
}

func (s *Session) failGPU(cause error) error {
	if s.gpuError == nil {
		s.gpuError = cause
		if !errors.Is(cause, ErrGPUDeviceFailed) {
			s.gpuError = fmt.Errorf("%w: %w", ErrGPUDeviceFailed, cause)
		}
	}
	return s.gpuError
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
