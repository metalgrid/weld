// Package sdl3 owns the SDL3 runtime adapter.
package sdl3

import (
	"errors"
	"fmt"
	"sync"
	"sync/atomic"

	"github.com/jupiterrider/purego-sdl3/sdl"
	"github.com/metalgrid/weld/ui"
)

// SDL_Quit is process-wide; only one Platform may own it at a time.
var platformInUse atomic.Bool

// Platform owns one SDL window and one rendering backend. Except for Wake,
// use it serially on the SDL main thread with the caller locked to that thread.
type Platform struct {
	ownsSDL       bool
	window        *sdl.Window
	windowID      sdl.WindowID
	windowFocused bool
	backend       Backend
	fallback      error
	gpu           platformGPU
	renderer      *sdl.Renderer
	text          *textRenderer
	images        map[string]*sdl.Texture
	textInput     textInputSession

	wakeMu    sync.Mutex // Serializes wake producers and disables them before SDL teardown.
	wakeEvent sdl.EventType
}

// NewPlatform initializes SDL video and creates a resizable window with the SDL renderer.
func NewPlatform(title string, width, height int32) (*Platform, error) {
	return NewPlatformWithBackend(title, width, height, BackendRenderer)
}

// NewPlatformWithBackend selects the rendering backend before returning.
// Only BackendAuto falls back to the SDL renderer on GPU startup failure.
// The caller must lock the SDL main thread before creating and using a Platform.
func NewPlatformWithBackend(title string, width, height int32, backend Backend) (*Platform, error) {
	switch backend {
	case BackendRenderer, BackendGPU, BackendAuto:
	default:
		return nil, fmt.Errorf("sdl3: unknown rendering backend %q", backend)
	}
	if !platformInUse.CompareAndSwap(false, true) {
		return nil, errors.New("sdl3: a Platform already owns SDL")
	}
	p := &Platform{ownsSDL: true}
	if !sdl.Init(sdl.InitVideo) {
		err := fmt.Errorf("sdl3: initialize video: %w", errors.New(sdl.GetError()))
		return nil, errors.Join(err, p.Close())
	}
	if backend != BackendRenderer {
		if err := p.startGPU(title, width, height); err == nil {
			p.backend = BackendGPU
		} else if backend == BackendGPU {
			return nil, errors.Join(err, p.Close())
		} else {
			p.fallback = err
		}
	}
	if p.backend != BackendGPU {
		if err := p.startRenderer(title, width, height); err != nil {
			return nil, errors.Join(p.fallback, err, p.Close())
		}
		p.backend = BackendRenderer
	}
	p.wakeEvent = sdl.EventType(sdl.RegisterEvents(1))
	if p.wakeEvent == 0 {
		return nil, errors.Join(errors.New("sdl3: allocate wake event type"), p.Close())
	}
	p.windowFocused = sdl.GetKeyboardFocus() == p.window
	p.textInput = textInputSession{
		start: p.startTextInput, clear: p.clearComposition,
		stop: p.stopTextInput, discard: p.discardTextEvents,
	}
	return p, nil
}

func (p *Platform) startRenderer(title string, width, height int32) error {
	if !sdl.CreateWindowAndRenderer(title, width, height, sdl.WindowResizable, &p.window, &p.renderer) {
		return fmt.Errorf("sdl3: create window and renderer: %w", errors.New(sdl.GetError()))
	}
	p.windowID = sdl.GetWindowID(p.window)
	if p.windowID == 0 {
		return fmt.Errorf("sdl3: get window ID: %w", errors.New(sdl.GetError()))
	}
	return nil
}

// Close ends text entry and shuts down SDL even if text input cleanup fails.
// Closing an already closed Platform has no effect.
func (p *Platform) Close() error {
	if !p.ownsSDL {
		return nil
	}
	p.wakeMu.Lock()
	p.wakeEvent = 0
	p.wakeMu.Unlock()

	err := p.textInput.sync(ui.TextInputIntent{})
	p.textInput = textInputSession{}
	p.closeImages()
	if p.text != nil {
		p.text.close()
		p.text = nil
	}
	if p.renderer != nil {
		sdl.DestroyRenderer(p.renderer)
		p.renderer = nil
	}
	if p.gpu != nil {
		err = errors.Join(err, p.gpu.close())
		p.gpu = nil
	}
	if p.window != nil {
		sdl.DestroyWindow(p.window)
		p.window = nil
	}
	p.windowID = 0
	p.windowFocused = false
	sdl.Quit()
	p.ownsSDL = false
	platformInUse.Store(false)
	return err
}

// WindowSize returns the current window client size.
func (p *Platform) WindowSize() (ui.Size, error) {
	var width int32
	var height int32
	if !sdl.GetWindowSize(p.window, &width, &height) {
		return ui.Size{}, fmt.Errorf("sdl3: get window size: %w", errors.New(sdl.GetError()))
	}
	return ui.Size{Width: float32(width), Height: float32(height)}, nil
}

// FrameSize returns the logical viewport for layout, or a zero size when the
// window is hidden, minimized, or has no drawable area.
func (p *Platform) FrameSize() (ui.Size, error) {
	if p.window == nil {
		return ui.Size{}, errors.New("sdl3: Platform is closed")
	}
	if sdl.GetWindowFlags(p.window)&(sdl.WindowHidden|sdl.WindowMinimized) != 0 {
		return ui.Size{}, nil
	}
	size, err := p.WindowSize()
	if err != nil {
		return ui.Size{}, err
	}
	if size.Width <= 0 || size.Height <= 0 {
		return ui.Size{}, nil
	}
	var width, height int32
	if !sdl.GetWindowSizeInPixels(p.window, &width, &height) {
		return ui.Size{}, fmt.Errorf("sdl3: get drawable size: %w", errors.New(sdl.GetError()))
	}
	if width <= 0 || height <= 0 {
		return ui.Size{}, nil
	}
	return size, nil
}

func (p *Platform) requireRenderer(operation string) error {
	if !p.ownsSDL {
		return errors.New("sdl3: Platform is closed")
	}
	if p.renderer == nil {
		return fmt.Errorf("sdl3: %s requires the SDL renderer; use DrawFrame with GPU", operation)
	}
	return nil
}

// Clear sets the draw color and clears the SDL renderer.
func (p *Platform) Clear(r, g, b, a uint8) error {
	if err := p.requireRenderer("clear"); err != nil {
		return err
	}
	if !sdl.SetRenderDrawColor(p.renderer, r, g, b, a) {
		return fmt.Errorf("sdl3: set render color: %w", errors.New(sdl.GetError()))
	}
	if !sdl.RenderClear(p.renderer) {
		return fmt.Errorf("sdl3: clear renderer: %w", errors.New(sdl.GetError()))
	}
	return nil
}

// Present displays the current SDL renderer contents.
func (p *Platform) Present() error {
	if err := p.requireRenderer("present"); err != nil {
		return err
	}
	if !sdl.RenderPresent(p.renderer) {
		return fmt.Errorf("sdl3: present renderer: %w", errors.New(sdl.GetError()))
	}
	return nil
}
