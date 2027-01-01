// Package sdl3 owns the SDL3 runtime adapter.
package sdl3

import (
	"cmp"
	"errors"
	"fmt"

	"github.com/jupiterrider/purego-sdl3/sdl"
	"github.com/metalgrid/weld/ui"
)

const defaultImageCacheBytes int64 = 64 << 20

// WindowStyle carries validated window settings from the runtime. Zero bounds
// leave the corresponding size limits unset.
type WindowStyle struct {
	Frameless, FixedSize, Fullscreen         bool
	MinWidth, MinHeight, MaxWidth, MaxHeight int32
}

func (s WindowStyle) creationFlags() sdl.WindowFlags {
	var flags sdl.WindowFlags
	if !s.FixedSize {
		flags |= sdl.WindowResizable
	}
	if s.Frameless {
		flags |= sdl.WindowBorderless
	}
	if s.Fullscreen {
		flags |= sdl.WindowFullscreen
	}
	if s.hasBounds() {
		flags |= sdl.WindowHidden
	}
	return flags
}

func (s WindowStyle) hasBounds() bool {
	return s.MinWidth != 0 || s.MinHeight != 0 || s.MaxWidth != 0 || s.MaxHeight != 0
}

// Show a bounded window only after SDL has its logical client size limits.
func (s WindowStyle) showBoundedWindow(window *sdl.Window) error {
	if !s.hasBounds() {
		return nil
	}
	if (s.MinWidth != 0 || s.MinHeight != 0) && !sdl.SetWindowMinimumSize(window, s.MinWidth, s.MinHeight) {
		return fmt.Errorf("sdl3: set window minimum size: %w", errors.New(sdl.GetError()))
	}
	if (s.MaxWidth != 0 || s.MaxHeight != 0) && !sdl.SetWindowMaximumSize(window, s.MaxWidth, s.MaxHeight) {
		return fmt.Errorf("sdl3: set window maximum size: %w", errors.New(sdl.GetError()))
	}
	if !sdl.ShowWindow(window) {
		return fmt.Errorf("sdl3: show bounded window: %w", errors.New(sdl.GetError()))
	}
	return nil
}

// PlatformOptions configures one SDL window. A zero ImageCacheBytes uses 64 MiB.
type PlatformOptions struct {
	Icon            ui.Image
	Cursors         map[ui.Cursor]CursorImage
	Title           string
	Width, Height   int32
	Backend         Backend
	Style           WindowStyle
	ImageCacheBytes int64
	Fonts           map[string]ui.Font
	FontBytes       int64

	// AppID configures the SDL identity of a standalone session. Shared windows ignore it.
	AppID string

	// InterceptNativeClose keeps SDL from posting a global quit when the last
	// standalone window requests close. Shared windows ignore this option.
	InterceptNativeClose bool
}

func (o PlatformOptions) validate() error {
	if err := o.Backend.validate(); err != nil {
		return err
	}
	if o.ImageCacheBytes < 0 {
		return fmt.Errorf("sdl3: image cache bytes must not be negative, got %d", o.ImageCacheBytes)
	}
	return nil
}

// Platform owns one SDL window and one rendering backend. Except for Wake,
// use it serially on the SDL main thread with the caller locked to that thread.
// A Platform must not be copied.
type Platform struct {
	customCursors   map[ui.Cursor]*sdl.Cursor
	refreshCursor   bool
	session         *Session // Set before publication and never changed.
	window          *sdl.Window
	windowID        sdl.WindowID
	windowFocused   bool
	backend         Backend
	fallback        error
	gpu             platformGPU
	renderer        *sdl.Renderer
	rounded         roundedMesh
	text            *textRenderer
	images          map[string]*sdl.Texture
	imageCacheBytes int64
	fonts           map[string]ui.Font
	bitmaps         bitmapCache[*sdl.Texture]
	textInput       textInputSession

	wakeEnabled bool // Protected by session.wakeMu.
}

// NewPlatform initializes SDL video and creates a resizable window with the SDL renderer.
func NewPlatform(title string, width, height int32) (*Platform, error) {
	return NewPlatformWithBackend(title, width, height, BackendRenderer)
}

// NewPlatformWithBackend opens a standalone window that owns a private
// Session. Closing the window also closes that Session. Only BackendAuto
// falls back to the SDL renderer. Call on the locked SDL main thread.
func NewPlatformWithBackend(title string, width, height int32, backend Backend) (*Platform, error) {
	return NewPlatformWithOptions(PlatformOptions{Title: title, Width: width, Height: height, Backend: backend})
}

// NewPlatformWithOptions opens a standalone window on the locked SDL main thread.
// Closing the window also closes its private Session.
func NewPlatformWithOptions(options PlatformOptions) (*Platform, error) {
	if err := options.validate(); err != nil {
		return nil, err
	}
	fonts, err := snapshotFonts(options.Fonts, options.FontBytes)
	if err != nil {
		return nil, err
	}
	options.Fonts = fonts
	s, err := openSession(options.AppID, true, options.InterceptNativeClose)
	if err != nil {
		return nil, err
	}
	p, err := s.newPlatform(options, (*Platform).startGPU)
	if err != nil {
		return nil, errors.Join(err, s.Close())
	}
	return p, nil
}

// newPlatform requires validated options with a private font snapshot.
func (s *Session) newPlatform(options PlatformOptions, startGPU func(*Platform, PlatformOptions) error) (*Platform, error) {
	if s.gpuError != nil {
		return nil, s.gpuError
	}
	p := &Platform{
		session: s, imageCacheBytes: cmp.Or(options.ImageCacheBytes, defaultImageCacheBytes), fonts: options.Fonts,
	}
	if options.Backend != BackendRenderer {
		err := startGPU(p, options)
		switch {
		case err == nil:
			p.backend = BackendGPU
		case errors.Is(err, ErrGPUDeviceFailed):
			return nil, errors.Join(s.failGPU(err), p.closeWindow())
		case options.Backend == BackendGPU:
			return nil, errors.Join(err, p.closeWindow())
		default:
			p.fallback = err
		}
	}
	if p.backend != BackendGPU {
		if err := p.startRenderer(options); err != nil {
			return nil, errors.Join(p.fallback, err, p.closeWindow())
		}
		p.backend = BackendRenderer
	}
	// A renderer or GPU fallback can recreate the window. Apply artwork
	// only to the final native handle. Desktop support is optional.
	if options.Icon != (ui.Image{}) {
		windowIcon(p.window, options.Icon)
	}
	p.createCustomCursors(options.Cursors)
	p.windowFocused = sdl.GetKeyboardFocus() == p.window
	p.textInput = textInputSession{
		start: p.startTextInput, clear: p.clearComposition,
		stop: p.stopTextInput, discard: p.discardTextEvents,
	}
	s.platforms[p.windowID] = p
	p.wakeEnabled = true // No producer can see p until it is returned.
	return p, nil
}

func (p *Platform) startRenderer(options PlatformOptions) error {
	if !sdl.CreateWindowAndRenderer(options.Title, options.Width, options.Height, options.Style.creationFlags(), &p.window, &p.renderer) {
		return fmt.Errorf("sdl3: create window and renderer: %w", errors.New(sdl.GetError()))
	}
	p.windowID = sdl.GetWindowID(p.window)
	if p.windowID == 0 {
		return fmt.Errorf("sdl3: get window ID: %w", errors.New(sdl.GetError()))
	}
	return options.Style.showBoundedWindow(p.window)
}

// Close releases the window and its resources even if text input cleanup
// fails. It shuts down SDL only for a standalone Platform. Closing an already
// closed Platform has no effect.
func (p *Platform) Close() error {
	if p.window == nil {
		return nil
	}
	if p.session.standalone {
		return p.session.Close()
	}
	delete(p.session.platforms, p.windowID)
	return p.closeWindow()
}

func (p *Platform) closeWindow() error {
	p.session.wakeMu.Lock()
	p.wakeEnabled = false
	p.session.wakeMu.Unlock()

	err := p.textInput.sync(ui.TextInputIntent{})
	p.textInput = textInputSession{}
	p.bitmaps.clear(sdl.DestroyTexture)
	p.closeCustomCursors()
	p.closeImages()
	if p.text != nil {
		p.text.close()
		p.text = nil
	}
	if p.renderer != nil {
		sdl.DestroyRenderer(p.renderer)
		p.renderer = nil
		p.rounded = roundedMesh{}
	}
	if p.gpu != nil {
		err = errors.Join(err, p.gpu.close())
		p.gpu = nil
	}
	p.fonts = nil
	windowID := p.windowID
	if p.window != nil {
		if p.session.transfer != nil {
			p.session.transfer.Forget(p.surface())
		}
		sdl.DestroyWindow(p.window)
		p.window = nil
	}
	p.windowID = 0
	p.windowFocused = false
	if windowID != 0 {
		p.session.discardWindowEvents(windowID)
	}
	return err
}

// SetFullscreen requests desktop fullscreen or windowed mode. SDL may apply
// the change asynchronously; a successful request is not confirmation.
func (p *Platform) SetFullscreen(fullscreen bool) error {
	if p.window == nil {
		return errors.New("sdl3: Platform is closed")
	}
	// Weld never selects an exclusive display mode, so SDL uses desktop fullscreen.
	if !sdl.SetWindowFullscreen(p.window, fullscreen) {
		return fmt.Errorf("sdl3: request fullscreen %t: %w", fullscreen, errors.New(sdl.GetError()))
	}
	return nil
}

// Fullscreen reports the current SDL state on the main thread, not the last
// requested state. It reports false after Close.
func (p *Platform) Fullscreen() bool {
	return p.window != nil && sdl.GetWindowFlags(p.window)&sdl.WindowFullscreen != 0
}

// WindowSize returns the current window client size, or an error after Close.
func (p *Platform) WindowSize() (ui.Size, error) {
	if p.window == nil {
		return ui.Size{}, errors.New("sdl3: Platform is closed")
	}
	var width int32
	var height int32
	if !sdl.GetWindowSize(p.window, &width, &height) {
		return ui.Size{}, fmt.Errorf("sdl3: get window size: %w", errors.New(sdl.GetError()))
	}
	return ui.Size{Width: float32(width), Height: float32(height)}, nil
}

// KeyboardFocused reports whether this live window has native keyboard focus.
func (p *Platform) KeyboardFocused() bool {
	return p.windowFocused && p.window != nil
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
	if p.window == nil {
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
