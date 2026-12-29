package main

import (
	"errors"
	"flag"
	"fmt"
	"os"
	"runtime"
	"time"

	"github.com/metalgrid/weld/internal/caret"
	"github.com/metalgrid/weld/internal/css"
	"github.com/metalgrid/weld/internal/runloop"
	"github.com/metalgrid/weld/internal/sdl3"
	"github.com/metalgrid/weld/ui"
)

const (
	defaultWidth    = 960
	defaultHeight   = 684
	maxDimension    = 1920
	frameDelay      = 16 * time.Millisecond
	frameTimeout    = 5 * time.Second
	defaultThemeDir = "themes/prism"
)

// prismPlatform is the SDL window-thread API used by interactive and one-shot frames.
type prismPlatform interface {
	runloop.EventSource
	FrameSize() (ui.Size, error)
	MeasureText(string, string, float32) (ui.Size, error)
	ShapeText(string, string, float32) (ui.TextGeometry, error)
	DrawFrame(ui.Color, []ui.PaintCommand, bool) (sdl3.FrameResult, error)
	SetTextInput(ui.TextInputIntent) error
	SyncTextInputArea(*ui.PaintContext) error
	Backend() sdl3.Backend
	FallbackReason() error
	Close() error
}

// prism owns the SDL platform and the gallery. All methods run on the locked
// SDL thread; native results invalidate frames and update native text state.
type prism struct {
	platform       prismPlatform
	gallery        *gallery
	dirty          bool
	layoutDirty    bool
	viewport       ui.Size
	blink          runloop.Blink
	blinkDeadlines *runloop.Deadlines
	blinkOwner     ui.ID
}

func init() {
	// SDL requires the startup thread to remain the video owner until shutdown.
	runtime.LockOSThread()
}

func main() {
	defer runtime.UnlockOSThread()
	backend := flag.String("backend", string(sdl3.BackendAuto), "rendering backend: gpu, renderer, or auto")
	themeName := flag.String("theme", "light", "initial theme: light or dark")
	width := flag.Int("width", defaultWidth, "window width in pixels")
	height := flag.Int("height", defaultHeight, "window height in pixels")
	screenshotPath := flag.String("screenshot", "", "write a PNG screenshot to this path")
	smoke := flag.Bool("smoke-test", false, "run the gallery interaction smoke test")
	themeDir := flag.String("theme-dir", defaultThemeDir, "directory containing base.css, light.css, and dark.css")
	flag.Parse()

	p := &prism{}
	if err := p.run(sdl3.Backend(*backend), *themeName, *width, *height, *screenshotPath, *smoke, *themeDir); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func (p *prism) run(backend sdl3.Backend, themeName string, width, height int, screenshotPath string, smoke bool, themeDir string) (runErr error) {
	if err := validatePrismDimensions(width, height); err != nil {
		return err
	}
	var theme css.Theme
	switch themeName {
	case "light":
		theme = css.ThemeLight
	case "dark":
		theme = css.ThemeDark
	default:
		return fmt.Errorf("prism: unknown theme %q", themeName)
	}

	platform, err := sdl3.NewPlatformWithBackend("Weld — Widget gallery", int32(width), int32(height), backend)
	if err != nil {
		return fmt.Errorf("prism: create platform: %w", err)
	}
	defer func() {
		runErr = errors.Join(runErr, platform.Close())
	}()
	if reason := platform.FallbackReason(); reason != nil {
		fmt.Fprintf(os.Stderr, "prism: auto backend fell back to %s: %v\n", platform.Backend(), reason)
	}

	g, err := newGallery(themeDir, theme)
	if err != nil {
		return fmt.Errorf("prism: create gallery: %w", err)
	}
	g.backend = string(platform.Backend())
	p.platform, p.gallery = platform, g

	if screenshotPath != "" {
		frame, err := p.waitForFrame(true, frameTimeout)
		if err != nil {
			return err
		}
		if err := frame.WriteScreenshot(screenshotPath); err != nil {
			return fmt.Errorf("prism: screenshot: %w", err)
		}
		if !smoke {
			return nil
		}
		// The screenshot records the pristine startup state before smoke starts.
	}
	if smoke {
		return p.runSmoke()
	}
	p.dirty, p.layoutDirty = true, true
	return p.runEventLoop()
}

func validatePrismDimensions(width, height int) error {
	var errs []error
	for _, dimension := range []struct {
		name  string
		value int
	}{
		{name: "width", value: width},
		{name: "height", value: height},
	} {
		if dimension.value <= 0 {
			errs = append(errs, fmt.Errorf("prism: %s must be positive, got %d", dimension.name, dimension.value))
		} else if dimension.value > maxDimension {
			errs = append(errs, fmt.Errorf("prism: %s must not exceed %d, got %d", dimension.name, maxDimension, dimension.value))
		}
	}
	return errors.Join(errs...)
}

// runEventLoop draws only when SDL reports invalidation or a GPU frame was skipped.
func (p *prism) runEventLoop() error {
	deadlines := &runloop.Deadlines{}
	p.blinkDeadlines = deadlines
	defer func() {
		p.stopBlink()
		p.blinkDeadlines = nil
	}()
	return runloop.New(p.platform, p.routeNative).Run("prism", runloop.Frame{
		Dirty:     &p.dirty,
		Size:      p.frameSize,
		Deadlines: deadlines,
		Draw: func(size ui.Size) (bool, error) {
			frame, err := p.drawFrameAt(size, false)
			return frame.Presented, err
		},
	})
}

func (p *prism) routeNative(result sdl3.EventResult) error {
	event := result.Event
	if result.SuppressKeyboard && (event.Type == ui.EventKeyDown || event.Type == ui.EventKeyUp) {
		event = ui.Event{}
	}
	cancelPointer := result.FocusLost || result.CancelPointer
	if event.Type == ui.EventNone && !result.Redraw && !result.GeometryChanged && !cancelPointer && !result.Wake {
		if result.MouseEntered || result.MouseLeft {
			p.syncCursor(result)
		}
		return nil
	}
	switch {
	case cancelPointer, result.MouseEntered, result.MouseLeft,
		event.Type == ui.EventPointerMove, event.Type == ui.EventPointerDown,
		event.Type == ui.EventPointerUp, event.Type == ui.EventMouseWheel:
		defer p.syncCursor(result)
	}
	// Mouse enter and leave can change the cursor without invalidating the frame.
	if result.Redraw || result.GeometryChanged || result.FocusLost || result.CancelPointer || result.Wake {
		p.dirty = true
	}
	g := p.gallery
	// Deliver SDL's cancellation before refreshing geometry or stopping native
	// input. It applies to the logical editor even if it is now invisible.
	if result.FocusLost && g.cancelPreedit() {
		p.layoutDirty = true
	}
	if cancelPointer {
		p.stopBlink()
		g.event(ui.Event{Type: ui.EventPointerCancel})
	}
	p.layoutDirty = p.layoutDirty || result.GeometryChanged || result.Wake
	if err := p.layoutForInput(); err != nil {
		return err
	}

	if event.Type != ui.EventNone {
		scroll, tab, theme := g.scroll, g.tabs.Selected(), g.theme.current()
		galleryOpen, controlsOpen := g.galleryOpen, g.controlsOpen
		hover := g.hover
		if g.eventWithModifiers(event, result.EditorKeys(p.platform, g.intent)) {
			p.dirty = true
			// Refresh before the next event if an edit, reset, or selection
			// could have changed the text geometry. Editor hover can also
			// change the field insets, even without an active selection.
			if event.Type != ui.EventPointerMove || g.editors[g.press] != nil ||
				g.editors[hover] != nil || g.editors[g.hover] != nil {
				p.layoutDirty = true
			}
		}
		// Refresh moved controls now, before reconciling the native owner.
		if p.viewport != (ui.Size{}) && (g.scroll != scroll || g.tabs.Selected() != tab ||
			g.theme.current() != theme || g.galleryOpen != galleryOpen || g.controlsOpen != controlsOpen) {
			p.layoutDirty = true
			if err := p.layoutForInput(); err != nil {
				return err
			}
		}
	}
	if err := p.syncTextInput(); err != nil {
		return err
	}
	if cancelPointer || p.viewport == (ui.Size{}) {
		return p.syncTextInputArea(nil)
	}
	return nil
}

func (p *prism) layoutForInput() error {
	if !p.layoutDirty && p.viewport != (ui.Size{}) {
		return nil
	}
	size, err := p.frameSize()
	if err != nil || size == (ui.Size{}) {
		return err
	}
	if err := p.recordGalleryLayout(size); err != nil {
		return fmt.Errorf("prism: layout for input: %w", err)
	}
	p.viewport, p.layoutDirty = size, false
	return nil
}

func (p *prism) recordGalleryLayout(size ui.Size) error {
	return sdl3.WithLayoutText(p.platform, func(measure ui.TextMeasurer, shape ui.TextShaper) error {
		return p.gallery.recordFrame(size, measure, shape)
	})
}

func (p *prism) syncTextInput() error {
	intent := p.gallery.intent()
	if p.blinkOwner != "" && (intent.Owner != p.blinkOwner || intent.Mode == ui.TextInputNone || !p.keyboardFocused()) {
		p.stopBlink()
	}
	if intent.Mode == ui.TextInputNone {
		// Stopping SDL's session discards native preedit; discard the logical
		// composition too so it cannot reappear when the editor is revealed.
		p.gallery.cancelPreedit()
	}
	if err := p.platform.SetTextInput(intent); err != nil {
		return fmt.Errorf("prism: sync text input: %w", err)
	}
	return nil
}

func (p *prism) frameSize() (ui.Size, error) {
	size, err := p.platform.FrameSize()
	if err != nil {
		return ui.Size{}, errors.Join(fmt.Errorf("prism: frame size: %w", err), p.syncTextInputArea(nil))
	}
	if size == (ui.Size{}) {
		p.stopBlink()
		p.gallery.event(ui.Event{Type: ui.EventPointerCancel})
		p.gallery.hits = p.gallery.hits[:0]
		p.gallery.body = ui.Rect{}
		p.gallery.maxScroll = 0
		p.viewport, p.layoutDirty = ui.Size{}, true
	}
	return size, nil
}

// runSmoke gives the gallery ownership of its interaction sequence while the
// platform supplies presented frames and synchronizes native text input.
func (p *prism) runSmoke() error {
	// The gallery owns its interactions but uses the platform for real frames.
	// Establish layout and a presented frame before it starts, then redraw the
	// final state after its interactions (including a screenshot+smoke run).
	if _, err := p.waitForFrame(false, frameTimeout); err != nil {
		return fmt.Errorf("prism: smoke: present startup frame: %w", err)
	}
	if err := p.gallery.smoke(); err != nil {
		return err
	}
	// The synthetic layout replaced gallery hit bounds without updating the
	// platform viewport. Refresh them before routing any queued native input.
	p.layoutDirty = true
	if _, err := p.waitForFrame(false, frameTimeout); err != nil {
		return fmt.Errorf("prism: smoke: present final frame: %w", err)
	}
	return nil
}

func (p *prism) waitForFrame(capture bool, timeout time.Duration) (sdl3.FrameResult, error) {
	deadline := time.Now().Add(timeout)
	loop := runloop.New(p.platform, p.routeNative)
	for time.Now().Before(deadline) {
		_, quit, err := loop.Drain(nil)
		if err != nil {
			return sdl3.FrameResult{}, err
		}
		if quit {
			return sdl3.FrameResult{}, errors.New("prism: window closed while waiting for a frame")
		}
		if !time.Now().Before(deadline) {
			break
		}
		frame, err := p.drawFrame(capture)
		if err != nil {
			return sdl3.FrameResult{}, err
		}
		if frame.Presented {
			return frame, nil
		}
		time.Sleep(min(frameDelay, time.Until(deadline)))
	}
	return sdl3.FrameResult{}, fmt.Errorf("prism: no frame presented within %s", timeout)
}

func (p *prism) drawFrame(capture bool) (sdl3.FrameResult, error) {
	size, err := p.frameSize()
	if err != nil {
		return sdl3.FrameResult{}, err
	}
	return p.drawFrameAt(size, capture)
}

func (p *prism) drawFrameAt(size ui.Size, capture bool) (_ sdl3.FrameResult, frameErr error) {
	var presented *ui.PaintContext
	var owner string
	var revision uint64
	animate := p.blinkDeadlines != nil && !capture
	defer func() {
		// Publish geometry only after a successful presentation. A skipped or
		// failed frame clears the previous native text-input area.
		if frameErr == nil {
			if err := p.syncTextInput(); err != nil {
				frameErr = err
				presented = nil
			}
		}
		frameErr = errors.Join(frameErr, p.syncTextInputArea(presented))
		if animate {
			intent := p.gallery.intent()
			if frameErr != nil || owner == "" || string(intent.Owner) != owner || intent.Mode == ui.TextInputNone || !p.keyboardFocused() {
				p.stopBlink()
			} else if presented != nil {
				p.blink.Sync(p.blinkDeadlines, &p.dirty, owner, revision, true, time.Now())
				p.blinkOwner = ui.ID(owner)
			}
		}
	}()
	if size == (ui.Size{}) {
		p.syncCursor(sdl3.EventResult{})
		return sdl3.FrameResult{}, nil
	}
	draw := (*galleryView).draw
	if animate && p.keyboardFocused() {
		draw = func(view *galleryView, size ui.Size) bool {
			ctx := view.ctx
			// The previous layout may not contain the editor. Observe the logical
			// focus, and verify visibility against the final pass below.
			caret.Begin(ctx, string(p.gallery.focus), &p.blink)
			defer func() { owner, revision = caret.End(ctx) }()
			return view.draw(size)
		}
	}
	if err := sdl3.WithLayoutText(p.platform, func(measure ui.TextMeasurer, shape ui.TextShaper) error {
		return p.gallery.recordFrameWithDraw(size, measure, shape, draw)
	}); err != nil {
		return sdl3.FrameResult{}, fmt.Errorf("prism: gallery frame: %w", err)
	}
	// The gallery owns the paint context because its text-input collector is
	// shared by child contexts and is not copied by PaintContext.Append.
	paintContext := p.gallery.paintContext
	if paintContext == nil {
		return sdl3.FrameResult{}, errors.New("prism: gallery frame returned no paint context")
	}
	p.viewport, p.layoutDirty = size, false
	if _, ok := paintContext.TextInputArea(ui.ID(owner)); !ok {
		owner = ""
	}

	p.syncCursor(sdl3.EventResult{})
	result, err := p.platform.DrawFrame(p.clearColor(), paintContext.Commands(), capture)
	if err != nil {
		return sdl3.FrameResult{}, fmt.Errorf("prism: draw frame: %w", err)
	}
	if result.Presented {
		presented = paintContext
	}
	return result, nil
}

// clearColor reads the active gallery CSS snapshot. GPU requires an opaque
// clear color; a missing or transparent window background becomes black.
func (p *prism) clearColor() ui.Color {
	color := p.gallery.theme.current().style("window", 0).RGBA("background-color")
	if color.A == 0 {
		return ui.Color{A: 255}
	}
	color.A = 255
	return color
}

func (p *prism) keyboardFocused() bool {
	platform, ok := p.platform.(interface{ KeyboardFocused() bool })
	return ok && platform.KeyboardFocused()
}

func (p *prism) stopBlink() {
	p.blink.Stop()
	p.blinkOwner = ""
}

func (p *prism) syncTextInputArea(frame *ui.PaintContext) error {
	if err := p.platform.SyncTextInputArea(frame); err != nil {
		return fmt.Errorf("prism: sync text input area: %w", err)
	}
	return nil
}
