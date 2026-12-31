package window

import (
	"errors"
	"fmt"
	"sync/atomic"
	"time"

	"github.com/jupiterrider/purego-sdl3/sdl"
	"github.com/metalgrid/weld/internal/sdl3"
	"github.com/metalgrid/weld/ui"
)

// Application lets callers create windows and request quit without keeping the
// dispatcher or native session alive after teardown.
type Application struct {
	active atomic.Pointer[application]
}

// CursorImage describes native cursor artwork for a resolved role.
type CursorImage = sdl3.CursorImage

// WindowStyle carries validated creation settings to either backend.
type WindowStyle = sdl3.WindowStyle

// WindowOptions is the validated configuration of one application window.
type WindowOptions struct {
	InterceptNativeClose     bool
	Style                    WindowStyle
	AppID                    string
	Icon                     ui.Image
	Cursors                  map[ui.Cursor]CursorImage
	Title, AccessibilityName string
	Width, Height            int32
	Backend                  string
	Background               ui.Color
	Primary                  bool
	ReducedMotion            bool
	ImageCacheBytes          int64
	Fonts                    map[string]ui.Font
	FontBytes                int64
}

func (o WindowOptions) platformOptions() sdl3.PlatformOptions {
	return sdl3.PlatformOptions{
		InterceptNativeClose: o.InterceptNativeClose,
		Style:                o.Style, AppID: o.AppID, Icon: o.Icon, Cursors: o.Cursors,
		Title: o.Title, Width: o.Width, Height: o.Height,
		Backend: sdl3.Backend(o.Backend), ImageCacheBytes: o.ImageCacheBytes,
		Fonts: o.Fonts, FontBytes: o.FontBytes,
	}
}

// RunApp gives the dispatcher one SDL session on the caller's locked startup thread.
func RunApp(setup func(*Application) error) error {
	return RunAppWithID("", setup)
}

// RunAppWithID applies the shared application ID before SDL starts.
func RunAppWithID(id string, setup func(*Application) error) (err error) {
	if err := checkStartupThread("RunApp"); err != nil {
		return err
	}
	session, err := sdl3.OpenSessionWithID(id)
	if err != nil {
		return fmt.Errorf("window: open SDL session: %w", err)
	}
	defer func() { err = errors.Join(err, session.Close()) }()

	source := sdlApplicationSource{session}
	dispatcher := newApplicationDispatcher(source, source.open, session.Wake, sdl.IsMainThread)
	dispatcher.app.notifications.id = id
	app := &Application{}
	app.active.Store(dispatcher.app)
	defer app.active.Store(nil)
	return dispatcher.run(func() error { return setup(app) })
}

// NewWindow forwards validated options and supplies the selected backend before build.
func (app *Application) NewWindow(options WindowOptions, build func(*Handle, string, error) (ui.Element, error)) (*Handle, error) {
	a := app.active.Load()
	if a == nil {
		return nil, errors.New("window: application is not running")
	}
	return a.newWindow(applicationWindowOptions{
		style: options.Style, icon: options.Icon, cursors: options.Cursors,
		title: options.Title, accessibilityName: options.AccessibilityName,
		width: options.Width, height: options.Height, backend: sdl3.Backend(options.Backend),
		background: options.Background, primary: options.Primary, imageCacheBytes: options.ImageCacheBytes,
		fonts: options.Fonts, fontBytes: options.FontBytes, reducedMotion: options.ReducedMotion,
	}, func(h *Handle) (ui.Element, error) {
		// The SDL dispatcher only opens *sdl3.Platform windows.
		selected, fallback := reportBackend(h.core.Load().platform.(*sdl3.Platform))
		return build(h, selected, fallback)
	})
}

// Quit is safe from any goroutine and is a no-op after shutdown.
func (app *Application) Quit() error {
	if a := app.active.Load(); a != nil {
		return a.Quit()
	}
	return nil
}

type sdlApplicationSource struct {
	session *sdl3.Session
}

func (s sdlApplicationSource) open(options applicationWindowOptions) (applicationPlatform, error) {
	return s.session.NewPlatformWithOptions(sdl3.PlatformOptions{
		Style: options.style, Icon: options.icon, Cursors: options.cursors,
		Title: options.title, Width: options.width, Height: options.height,
		Backend: options.backend, ImageCacheBytes: options.imageCacheBytes,
		Fonts: options.fonts, FontBytes: options.fontBytes,
	})
}

func (s sdlApplicationSource) poll() (applicationEvent, bool) {
	event, ok := s.session.PollEventResult()
	return adaptSessionEvent(event), ok
}

func (s sdlApplicationSource) wait() (applicationEvent, error) {
	event, err := s.session.WaitEvent()
	return adaptSessionEvent(event), err
}

func (s sdlApplicationSource) waitTimeout(timeout time.Duration) (applicationEvent, bool, error) {
	event, ok, err := s.session.WaitEventTimeout(timeout)
	return adaptSessionEvent(event), ok, err
}

func adaptSessionEvent(event sdl3.SessionEvent) applicationEvent {
	result := applicationEvent{result: event.Result, quit: event.Quit, close: event.Close}
	if event.Target != nil {
		result.target = event.Target
	}
	return result
}
