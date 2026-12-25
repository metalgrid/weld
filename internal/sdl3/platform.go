// Package sdl3 owns the SDL3 runtime adapter.
package sdl3

import (
	"errors"
	"fmt"

	"github.com/jupiterrider/purego-sdl3/sdl"
	"github.com/metalgrid/weld/ui"
)

// Platform owns one SDL window and its renderer.
type Platform struct {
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
	if !sdl.Init(sdl.InitVideo) {
		return nil, fmt.Errorf("sdl3: initialize video: %w", errors.New(sdl.GetError()))
	}

	var window *sdl.Window
	var renderer *sdl.Renderer
	if !sdl.CreateWindowAndRenderer(title, width, height, sdl.WindowResizable, &window, &renderer) {
		message := sdl.GetError()
		if renderer != nil {
			sdl.DestroyRenderer(renderer)
		}
		if window != nil {
			sdl.DestroyWindow(window)
		}
		sdl.Quit()
		return nil, fmt.Errorf("sdl3: create window and renderer: %w", errors.New(message))
	}

	p := &Platform{window: window, renderer: renderer}
	p.windowID = sdl.GetWindowID(window)
	if p.windowID == 0 {
		err := fmt.Errorf("sdl3: get window ID: %w", errors.New(sdl.GetError()))
		return nil, errors.Join(err, p.Close())
	}
	p.windowFocused = sdl.GetKeyboardFocus() == window
	p.textInput = textInputSession{
		start: p.startTextInput, clear: p.clearComposition,
		stop: p.stopTextInput, discard: p.discardTextEvents,
	}
	return p, nil
}

// Close ends text entry and shuts down SDL even if text input cleanup fails.
func (p *Platform) Close() error {
	err := p.textInput.sync(ui.TextInputIntent{})
	p.closeImages()
	if p.text != nil {
		p.text.close()
		p.text = nil
	}
	sdl.DestroyRenderer(p.renderer)
	sdl.DestroyWindow(p.window)
	sdl.Quit()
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

// Clear sets the draw color and clears the renderer.
func (p *Platform) Clear(r, g, b, a uint8) error {
	if !sdl.SetRenderDrawColor(p.renderer, r, g, b, a) {
		return fmt.Errorf("sdl3: set render color: %w", errors.New(sdl.GetError()))
	}
	if !sdl.RenderClear(p.renderer) {
		return fmt.Errorf("sdl3: clear renderer: %w", errors.New(sdl.GetError()))
	}
	return nil
}

// Present displays the current renderer contents.
func (p *Platform) Present() error {
	if !sdl.RenderPresent(p.renderer) {
		return fmt.Errorf("sdl3: present renderer: %w", errors.New(sdl.GetError()))
	}
	return nil
}
