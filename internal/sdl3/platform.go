// Package sdl3 owns the SDL3 runtime adapter.
package sdl3

import (
	"errors"
	"fmt"
	"sync/atomic"

	"github.com/jupiterrider/purego-sdl3/sdl"
	"github.com/metalgrid/weld/ui"
)

// SDL_Quit is process-wide; only one Platform may own it at a time.
var platformInUse atomic.Bool

// Platform owns one SDL window and its renderer. Use it serially on the SDL main thread.
type Platform struct {
	ownsSDL       bool
	window        *sdl.Window
	windowID      sdl.WindowID
	windowFocused bool
	renderer      *sdl.Renderer
	text          *textRenderer
	images        map[string]*sdl.Texture
	textInput     textInputSession
}

// NewPlatform initializes SDL video and creates a resizable window and renderer.
func NewPlatform(title string, width, height int32) (*Platform, error) {
	if !platformInUse.CompareAndSwap(false, true) {
		return nil, errors.New("sdl3: a Platform already owns SDL")
	}
	p := &Platform{ownsSDL: true}
	if !sdl.Init(sdl.InitVideo) {
		err := fmt.Errorf("sdl3: initialize video: %w", errors.New(sdl.GetError()))
		return nil, errors.Join(err, p.Close())
	}
	if !sdl.CreateWindowAndRenderer(title, width, height, sdl.WindowResizable, &p.window, &p.renderer) {
		err := fmt.Errorf("sdl3: create window and renderer: %w", errors.New(sdl.GetError()))
		return nil, errors.Join(err, p.Close())
	}
	p.windowID = sdl.GetWindowID(p.window)
	if p.windowID == 0 {
		err := fmt.Errorf("sdl3: get window ID: %w", errors.New(sdl.GetError()))
		return nil, errors.Join(err, p.Close())
	}
	p.windowFocused = sdl.GetKeyboardFocus() == p.window
	p.textInput = textInputSession{
		start: p.startTextInput, clear: p.clearComposition,
		stop: p.stopTextInput, discard: p.discardTextEvents,
	}
	return p, nil
}

// Close ends text entry and shuts down SDL even if text input cleanup fails.
// Closing an already closed Platform has no effect.
func (p *Platform) Close() error {
	if !p.ownsSDL {
		return nil
	}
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
