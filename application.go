package weld

import (
	"errors"

	"github.com/metalgrid/weld/internal/window"
	"github.com/metalgrid/weld/ui"
)

// Application is a handle to one invocation of RunApp. Its zero value is
// inactive. A handle retained after RunApp exits does not keep windows alive.
type Application struct {
	handle *window.Application
	id     string
}

// RunApp runs an application on the process startup thread. Call it directly
// from main and use runtime.LockOSThread in your application's init, as for
// Run. Do not initialize SDL separately. Run and RunApp cannot overlap.
//
// Setup runs once before the event loop. After setup or a callback returns,
// RunApp exits if there are no windows. RunAppWithOptions also supports
// background lifetime with SetTray. Closing an explicit primary window,
// Quit, an accepted native Quit, or a terminal runtime error ends RunApp
// even if other windows remain. Panics propagate after teardown.
func RunApp(setup func(*Application) error) error {
	return RunAppWithOptions(AppOptions{}, setup)
}

// RunAppWithOptions follows the same lifecycle as RunApp. It sets the
// application identity before the native session starts.
func RunAppWithOptions(options AppOptions, setup func(*Application) error) error {
	if err := options.validate(); err != nil {
		return err
	}
	if setup == nil {
		return errors.New("weld: setup callback is required")
	}
	return withRuntime(func() error {
		return window.RunAppWithID(options.ID, func(handle *window.Application) error {
			return setup(&Application{handle: handle, id: options.ID})
		})
	})
}

// NewWindow opens a window and builds its tree synchronously. Call it only on
// the application thread during setup or a UI callback, not from another
// window's build, during a native Quit vote, or during shutdown. Build follows the
// same tree rules as Run. On success it receives the same handle that NewWindow
// returns. Close during build takes effect only after a successful build. A
// failed build closes the provisional window and discards its work without
// closing siblings.
func (app *Application) NewWindow(options Options, build func(*Window) (ui.Element, error)) (*Window, error) {
	if err := options.validate(build == nil); err != nil {
		return nil, err
	}
	if app.handle == nil {
		return nil, errors.New("weld: application is not running")
	}
	if options.AppID != "" && options.AppID != app.id {
		return nil, errors.New("weld: window AppID conflicts with application ID")
	}
	var w *Window
	_, err := app.handle.NewWindow(options.windowOptions(), func(h *window.Handle, backend string, fallback error) (ui.Element, error) {
		w = options.bindWindow(h, backend, fallback)
		return build(w)
	})
	if err != nil {
		return nil, err
	}
	return w, nil
}

// Quit requests graceful shutdown of all windows and cancels unstarted posted
// callbacks. It is safe from any goroutine and does not wait for teardown.
// Repeated calls are safe; if waking the event loop fails, Quit returns an
// error without scheduling shutdown and may be retried.
func (app *Application) Quit() error {
	if app.handle != nil {
		return app.handle.Quit()
	}
	return nil
}
