package weld_test

import (
	"errors"
	"fmt"
	"sync"
	"sync/atomic"

	"github.com/metalgrid/weld"
	"github.com/metalgrid/weld/ui"
)

func checkDummyApplication() {
	assert := func(ok bool, label string, got any) {
		if !ok {
			panic(fmt.Sprintf("%s: %v", label, got))
		}
	}
	requireOK := func(err error) { assert(err == nil, "unexpected error", err) }
	requireError := func(err error, label string) {
		assert(err != nil, label+" must fail", err)
	}
	checkClosed := func(w *weld.Window) {
		if w == nil {
			return
		}
		assert(errors.Is(w.Post(func() error { return nil }), weld.ErrWindowClosed), "closed Window.Post must return ErrWindowClosed", w.Post(nil))
		requireOK(w.Close())
	}
	build := func(id ui.ID) func(*weld.Window) (ui.Element, error) {
		return func(*weld.Window) (ui.Element, error) { return ui.NewColumn(id), nil }
	}
	opts := func(primary bool) weld.Options {
		return weld.Options{Title: "Weld application", Width: 160, Height: 100, Backend: weld.BackendRenderer, Primary: primary}
	}
	open := func(app *weld.Application, primary bool) (*weld.Window, error) {
		return app.NewWindow(opts(primary), build("root"))
	}
	closeDuringSetup := func(app *weld.Application, primary bool, handle **weld.Window) {
		var err error
		*handle, err = open(app, primary)
		requireOK(err)
		requireOK((*handle).Close())
	}

	// Zero windows are not a reason to enter the event loop during setup.
	var zeroFirst, zeroSecond *weld.Window
	requireOK(weld.RunApp(func(app *weld.Application) error {
		closeDuringSetup(app, false, &zeroFirst)
		closeDuringSetup(app, false, &zeroSecond)
		return nil
	}))
	checkClosed(zeroFirst)
	checkClosed(zeroSecond)

	// Duplicate IDs in separate windows are independent, and closing either
	// ordinary window leaves the other able to run work.
	var first, second *weld.Window
	var secondRan bool
	requireOK(weld.RunApp(func(app *weld.Application) error {
		var err error
		first, err = open(app, false)
		requireOK(err)
		second, err = open(app, false)
		requireOK(err)
		requireOK(first.Post(func() error { return first.Close() }))
		requireOK(second.Post(func() error {
			secondRan = true
			return second.Close()
		}))
		return nil
	}))
	assert(secondRan, "ordinary sibling work did not run", nil)
	checkClosed(first)
	checkClosed(second)

	// An explicit primary closes the whole application, without assuming which
	// sibling's callback the loop visits first.
	for _, primaryFirst := range []bool{false, true} {
		var primary, sibling *weld.Window
		var pending atomic.Bool
		requireOK(weld.RunApp(func(app *weld.Application) error {
			if primaryFirst {
				var err error
				primary, err = open(app, true)
				requireOK(err)
				sibling, err = open(app, false)
				requireOK(err)
			} else {
				var err error
				sibling, err = open(app, false)
				requireOK(err)
				primary, err = open(app, true)
				requireOK(err)
			}
			requireOK(sibling.Post(func() error { return primary.Close() }))
			requireOK(sibling.Post(func() error { pending.Store(true); return nil }))
			return nil
		}))
		assert(!pending.Load(), "pending sibling work survived primary close", nil)
		checkClosed(primary)
		checkClosed(sibling)
	}

	// A failed primary build publishes no primary role and leaves its sibling
	// and queued work alive. The escaped handle is already closed.
	wantBuild := errors.New("test application build error")
	var escaped, failedHandle, sibling, primary *weld.Window
	var siblingRan bool
	requireOK(weld.RunApp(func(app *weld.Application) error {
		var err error
		sibling, err = open(app, false)
		requireOK(err)
		escaped, err = app.NewWindow(opts(true), func(w *weld.Window) (ui.Element, error) {
			failedHandle = w
			requireOK(w.Post(func() error { panic("failed build ran queued work") }))
			return nil, wantBuild
		})
		requireError(err, "failed primary build")
		assert(escaped == nil, "failed primary build returned a handle", escaped)
		assert(errors.Is(err, wantBuild), "failed primary build error identity", err)
		primary, err = open(app, true)
		requireOK(err)
		requireOK(sibling.Post(func() error { siblingRan = true; return primary.Close() }))
		return nil
	}))
	assert(siblingRan, "sibling work did not run after failed primary build", nil)
	checkClosed(failedHandle)
	checkClosed(sibling)
	checkClosed(primary)

	// A second primary is rejected without opening another native window.
	requireOK(weld.RunApp(func(app *weld.Application) error {
		var primary *weld.Window
		var err error
		primary, err = open(app, true)
		requireOK(err)
		var duplicate *weld.Window
		duplicate, err = open(app, true)
		requireError(err, "duplicate primary")
		assert(duplicate == nil, "duplicate primary returned a handle", duplicate)
		return primary.Close()
	}))

	// Stale handles from an earlier application cannot close or post to a new one.
	var stale, current *weld.Window
	requireOK(weld.RunApp(func(app *weld.Application) error {
		var err error
		stale, err = open(app, true)
		requireOK(err)
		return stale.Close()
	}))
	requireOK(weld.RunApp(func(app *weld.Application) error {
		var err error
		current, err = open(app, true)
		requireOK(err)
		requireOK(stale.Close())
		assert(errors.Is(stale.Post(func() error { return nil }), weld.ErrWindowClosed), "stale handle accepted work", nil)
		return current.Close()
	}))
	checkClosed(stale)
	checkClosed(current)

	// Construction is synchronous on the UI thread during setup or callbacks.
	// Both wrong-thread and recursive construction are rejected.
	var wrongThread, recursive *weld.Window
	requireOK(weld.RunApp(func(app *weld.Application) error {
		var primary *weld.Window
		var err error
		primary, err = open(app, true)
		requireOK(err)
		result := make(chan struct {
			window *weld.Window
			err    error
		}, 1)
		go func() {
			w, err := app.NewWindow(opts(false), build("wrong-thread"))
			result <- struct {
				window *weld.Window
				err    error
			}{w, err}
		}()
		got := <-result
		wrongThread = got.window
		requireError(got.err, "wrong-thread construction")
		assert(wrongThread == nil, "wrong-thread construction returned a handle", wrongThread)
		recursive, err = app.NewWindow(opts(false), func(*weld.Window) (ui.Element, error) {
			_, nestedErr := open(app, false)
			requireError(nestedErr, "recursive construction")
			return ui.NewColumn("recursive"), nil
		})
		requireOK(err)
		requireOK(recursive.Close())
		return primary.Close()
	}))
	assert(wrongThread == nil, "wrong-thread construction returned a handle", wrongThread)
	checkClosed(recursive)

	// Closing the last ordinary window during its callback does not prevent its
	// replacement from becoming the next and final live window.
	var closing, replacement *weld.Window
	requireOK(weld.RunApp(func(app *weld.Application) error {
		var err error
		closing, err = open(app, false)
		requireOK(err)
		requireOK(closing.Post(func() error {
			requireOK(closing.Close())
			var openErr error
			replacement, openErr = open(app, false)
			requireOK(openErr)
			return replacement.Close()
		}))
		return nil
	}))
	checkClosed(closing)
	checkClosed(replacement)

	// Panics unwind through all window cleanup and propagate unchanged.
	const panicValue = "test application panic"
	var panickedFirst, panickedSecond *weld.Window
	func() {
		defer func() {
			got := recover()
			assert(got == panicValue, "application panic identity", got)
		}()
		_ = weld.RunApp(func(app *weld.Application) error {
			var err error
			panickedFirst, err = open(app, false)
			requireOK(err)
			panickedSecond, err = open(app, false)
			requireOK(err)
			return panickedSecond.Post(func() error { panic(panicValue) })
		})
	}()
	checkClosed(panickedFirst)
	checkClosed(panickedSecond)

	// RunApp and Run share one activity guard in both directions.
	requireOK(weld.RunApp(func(app *weld.Application) error {
		primary, err := open(app, true)
		requireOK(err)
		err = weld.Run(opts(false), build("run-during-run-app"))
		requireError(err, "Run during RunApp")
		err = weld.RunApp(func(*weld.Application) error { return nil })
		requireError(err, "reentrant RunApp")
		return primary.Close()
	}))
	var runHandle *weld.Window
	requireOK(weld.Run(opts(false), func(w *weld.Window) (ui.Element, error) {
		runHandle = w
		err := weld.RunApp(func(*weld.Application) error { return nil })
		requireError(err, "RunApp during Run")
		err = weld.Run(opts(false), build("nested-run"))
		requireError(err, "reentrant Run")
		requireOK(w.Post(w.Close))
		return ui.NewColumn("run"), nil
	}))
	checkClosed(runHandle)

	// Concurrent Quit calls are safe and idempotent, including after shutdown.
	var quitWindow *weld.Window
	var quitApp *weld.Application
	requireOK(weld.RunApp(func(app *weld.Application) error {
		quitApp = app
		var err error
		quitWindow, err = open(app, true)
		requireOK(err)
		requireOK(quitApp.Quit())
		return quitApp.Quit()
	}))
	requireOK(quitApp.Quit())
	requireOK(quitWindow.Close())
	requireOK(weld.RunApp(func(app *weld.Application) error {
		var err error
		quitWindow, err = open(app, true)
		requireOK(err)
		const workers = 16
		start := make(chan struct{})
		results := make(chan error, workers)
		var wg sync.WaitGroup
		for range workers {
			wg.Go(func() { <-start; results <- app.Quit() })
		}
		close(start)
		wg.Wait()
		close(results)
		for err := range results {
			requireOK(err)
		}
		return nil
	}))
	checkClosed(quitWindow)
}
