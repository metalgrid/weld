package sdl3

import (
	"errors"
	"fmt"
	"sync"
	"sync/atomic"

	"github.com/jupiterrider/purego-sdl3/sdl"
	"github.com/jupiterrider/purego-sdl3/ttf"
	"github.com/metalgrid/weld/ui"
)

// SDL_Quit is process-wide; only one Session may own it at a time.
var sessionInUse atomic.Bool

// SDL does not reclaim registered user event types on quit. Reuse the type,
// not the queue: every Session starts with a new queue and its own wake lock.
var registerWakeEvent = sync.OnceValue(func() sdl.EventType {
	return sdl.EventType(sdl.RegisterEvents(1))
})

type transferClient interface {
	Attach()
	Start(uintptr, ui.DragData) uint64
	Choose(uintptr, uint64, ui.DropChoice)
	Finish(uint64, bool)
	Cancel(uint64)
	CancelResult(uint64) ui.DragResult
	Receive(uintptr, uint64, int64)
	Drain()
	Forget(uintptr)
	ReadClipboard() (string, error)
	WriteClipboard(string) error
	Close()
}

// Session owns SDL video, its global event queue, and native cursor handles.
// Except for Wake, use it serially on the SDL main thread with the caller locked to that thread.
// A Session must not be copied.
type Session struct {
	transfers  transferQueue
	transfer   transferClient
	identity   appIdentity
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
func OpenSession() (*Session, error) { return OpenSessionWithID("") }

// OpenSessionWithID opens a shared SDL session with the given compositor app ID.
// An empty ID leaves SDL's existing identity behavior unchanged.
func OpenSessionWithID(id string) (*Session, error) { return openSession(id, false, false) }

func openSession(id string, standalone, interceptNativeClose bool) (_ *Session, err error) {
	if !sessionInUse.CompareAndSwap(false, true) {
		return nil, errors.New("sdl3: a Session already owns SDL")
	}
	identity, err := newAppIdentity(id)
	if err != nil {
		sessionInUse.Store(false)
		return nil, err
	}
	s := &Session{}
	transfer := s.prepareTransfer()
	defer func() {
		if err != nil {
			sdl.Quit()
			if transfer != nil {
				transfer.Close()
			}
			err = errors.Join(err, identity.restore())
			sessionInUse.Store(false)
		}
	}()
	if !sdl.Init(sdl.InitVideo) {
		return nil, fmt.Errorf("sdl3: initialize video: %w", errors.New(sdl.GetError()))
	}
	if transfer != nil && sdl.GetCurrentVideoDriver() != "wayland" {
		sdl.ClearProperty(sdl.GetGlobalProperties(), "SDL.video.wayland.wl_display")
		transfer.Close()
		transfer = nil
	}
	// The synthesized global quit would bypass the caller's window close
	// policy. SDL_Quit clears this override when the session ends.
	if (!standalone || interceptNativeClose) && !sdl.SetHintWithPriority(sdl.HintQuitOnLastWindowClose, "0", sdl.HintOverride) {
		return nil, errors.New("sdl3: disable automatic quit on last window close")
	}
	wakeEvent := registerWakeEvent()
	if wakeEvent == 0 {
		return nil, errors.New("sdl3: allocate wake event type")
	}
	*s = Session{
		transfer:  transfer,
		identity:  identity,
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
	}
	if transfer != nil {
		// Some compositors send an offer to both data devices. Do not let
		// SDL read files or text before a Weld target accepts the drop.
		sdl.SetEventEnabled(sdl.EventDropFile, false)
		sdl.SetEventEnabled(sdl.EventDropText, false)
		s.transfers.typ = registerTransferEvent()
		transfer.Attach()
	}
	return s, nil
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
	if s.transfer != nil {
		s.transfer.Close()
		s.transfer = nil
	}
	err = errors.Join(err, s.identity.restore())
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
