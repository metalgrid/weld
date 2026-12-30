package weld_test

import (
	"errors"
	"fmt"
	"image"
	"strings"
	"sync"
	"sync/atomic"

	"github.com/metalgrid/weld"
	"github.com/metalgrid/weld/ui"
	"github.com/metalgrid/weld/ui/widget"
)

type applicationTest struct{}

func checkDummyApplication() {
	t := applicationTest{}
	t.zeroWindowsDuringSetup()
	t.branding()
	t.rejectsNegativeImageCacheBytes()
	t.rejectsInvalidFontOptions()
	t.duplicateWidgetIDsAndIndependentClose()
	t.queuedFocus()
	t.primaryClosePolicies()
	t.failedPrimaryBuild()
	t.duplicatePrimary()
	t.staleHandles()
	t.futureDialogOwnership()
	t.constructionThreadAndRecursion()
	t.replaceClosingLastWindow()
	t.panicCleanup()
	t.runAppAndRunGuards()
	t.concurrentAndRepeatedQuit()
}

func (applicationTest) assert(ok bool, label string, got any) {
	if !ok {
		panic(fmt.Sprintf("%s: %v", label, got))
	}
}

func (t applicationTest) requireOK(err error) {
	t.assert(err == nil, "unexpected error", err)
}

func (t applicationTest) requireError(err error, label string) {
	t.assert(err != nil, label+" must fail", err)
}

func (t applicationTest) checkClosed(w *weld.Window) {
	t.assert(w != nil, "expected a window handle", w)
	err := w.Post(func() error { return nil })
	t.assert(errors.Is(err, weld.ErrWindowClosed), "closed Window.Post must return ErrWindowClosed", err)
	err = w.RequestFocus("shared")
	t.assert(errors.Is(err, weld.ErrWindowClosed), "closed Window.RequestFocus must return ErrWindowClosed", err)
	err = w.RequestBlur()
	t.assert(errors.Is(err, weld.ErrWindowClosed), "closed Window.RequestBlur must return ErrWindowClosed", err)
	t.requireOK(w.Close())
}

func (applicationTest) options(primary bool) weld.Options {
	return weld.Options{Title: "Weld application", Width: 160, Height: 100, Backend: weld.BackendRenderer, Primary: primary}
}

func (applicationTest) build(id ui.ID) func(*weld.Window) (ui.Element, error) {
	return func(*weld.Window) (ui.Element, error) { return ui.NewColumn(id), nil }
}

func (t applicationTest) open(app *weld.Application, primary bool) (*weld.Window, error) {
	return app.NewWindow(t.options(primary), t.build("root"))
}

func (t applicationTest) mustOpen(app *weld.Application, primary bool) *weld.Window {
	w, err := t.open(app, primary)
	t.requireOK(err)
	return w
}

func (t applicationTest) branding() {
	const id = "org.example.Weld"
	base, err := ui.NewImage(image.NewRGBA(image.Rect(0, 0, 16, 16)))
	t.requireOK(err)
	double, err := ui.NewImage(image.NewRGBA(image.Rect(0, 0, 32, 32)))
	t.requireOK(err)
	opt := t.options(false)
	opt.AppID = id
	opt.Icon = base
	role := weld.CursorImage{Image: base, Image2x: double, Hotspot: image.Pt(4, 11)}
	opt.Cursors = map[ui.Cursor]weld.CursorImage{ui.CursorPointer: role}
	t.requireOK(weld.Run(opt, func(w *weld.Window) (ui.Element, error) {
		return ui.NewColumn("root"), w.Close()
	}))
	t.requireOK(weld.RunAppWithOptions(weld.AppOptions{ID: id}, func(app *weld.Application) error {
		for _, appID := range []string{"", id} {
			opt.AppID = appID
			w, err := app.NewWindow(opt, t.build("branded"))
			t.requireOK(err)
			t.requireOK(w.Close())
		}
		opt.AppID = "org.example.Conflict"
		_, err := app.NewWindow(opt, t.build("invalid"))
		t.requireError(err, "conflicting AppID")
		return nil
	}))
	for _, bad := range []string{"bad id", "../app", "org..name", "org.\x00bad", strings.Repeat("a", 256)} {
		t.requireError(weld.RunAppWithOptions(weld.AppOptions{ID: bad}, func(*weld.Application) error { panic("invalid ID reached setup") }), "invalid ID")
	}
	opt.AppID = id
	for _, bad := range []map[ui.Cursor]weld.CursorImage{
		{ui.CursorAuto: role}, {255: role}, {ui.CursorDefault: {}},
		{ui.CursorPointer: {Image: base, Hotspot: image.Pt(-1, 0)}},
		{ui.CursorPointer: {Image: base, Hotspot: image.Pt(0, 16)}},
		{ui.CursorPointer: {Image: base, Image2x: base}},
	} {
		opt.Cursors = bad
		t.requireError(weld.Run(opt, func(*weld.Window) (ui.Element, error) { panic("invalid cursor reached build") }), "invalid cursor")
	}
}

func (t applicationTest) zeroWindowsDuringSetup() {
	// A setup that never opens a window must finish without dispatching.
	t.requireOK(weld.RunApp(func(*weld.Application) error { return nil }))

	var windows []*weld.Window
	t.requireOK(weld.RunApp(func(app *weld.Application) error {
		for range 2 {
			w := t.mustOpen(app, false)
			t.requireOK(w.Close())
			windows = append(windows, w)
		}
		return nil
	}))
	for _, w := range windows {
		t.checkClosed(w)
	}
}

func (t applicationTest) rejectsNegativeImageCacheBytes() {
	t.requireOK(weld.RunApp(func(app *weld.Application) error {
		options := t.options(false)
		options.ImageCacheBytes = -1
		w, err := app.NewWindow(options, func(*weld.Window) (ui.Element, error) {
			panic("negative image cache budget reached build")
		})
		t.assert(w == nil && err != nil && strings.Contains(err.Error(), "image cache bytes must not be negative"),
			"negative image cache budget must be rejected", err)
		return nil
	}))
}

func (t applicationTest) rejectsInvalidFontOptions() {
	t.requireOK(weld.RunApp(func(app *weld.Application) error {
		negativeBudget := t.options(false)
		negativeBudget.FontBytes = -1
		invalidFace := t.options(false)
		var invalidFont ui.Font
		invalidFace.Fonts = map[string]ui.Font{"custom": invalidFont}
		for _, options := range []weld.Options{negativeBudget, invalidFace} {
			w, err := app.NewWindow(options, func(*weld.Window) (ui.Element, error) {
				panic("invalid font options reached build")
			})
			t.assert(w == nil && err != nil && strings.Contains(strings.ToLower(err.Error()), "font"),
				"invalid font options must be rejected", err)
		}
		return t.mustOpen(app, true).Close()
	}))
}

func (t applicationTest) duplicateWidgetIDsAndIndependentClose() {
	build := func(*weld.Window) (ui.Element, error) {
		return ui.NewColumn("root", widget.NewButton("shared-widget", "Duplicate", widget.DefaultStyle(), nil)), nil
	}
	var first, second *weld.Window
	var secondRan bool
	t.requireOK(weld.RunApp(func(app *weld.Application) error {
		var err error
		options := t.options(false)
		options.ImageCacheBytes = 1 << 30
		first, err = app.NewWindow(options, build)
		t.requireOK(err)
		second, err = app.NewWindow(t.options(false), build)
		t.requireOK(err)
		t.requireOK(first.Post(func() error { return first.Close() }))
		t.requireOK(second.Post(func() error {
			secondRan = true
			return second.Close()
		}))
		return nil
	}))
	t.assert(secondRan, "ordinary sibling work did not run", nil)
	t.checkClosed(first)
	t.checkClosed(second)
}

func (t applicationTest) queuedFocus() {
	style := widget.DefaultStyle()
	first := widget.NewButton("shared", "First", style, func() { panic("focus activated first button") })
	second := widget.NewButton("shared", "Second", style, func() { panic("focus activated second button") })
	var one, two *weld.Window
	var ran bool
	t.requireOK(weld.RunApp(func(app *weld.Application) error {
		var err error
		one, err = app.NewWindow(t.options(false), func(w *weld.Window) (ui.Element, error) {
			// Use a producer goroutine during build. No UI state may change inline.
			result := make(chan error, 1)
			go func() { result <- w.RequestFocus(first.ID()) }()
			t.requireOK(<-result)
			t.assert(!first.StateMetadata().Focus, "focus ran during build", nil)
			return first, nil
		})
		t.requireOK(err)
		two, err = app.NewWindow(t.options(false), func(*weld.Window) (ui.Element, error) { return second, nil })
		t.requireOK(err)
		return one.Post(func() error {
			t.assert(first.StateMetadata().Focus, "first window did not focus its own ID", nil)
			t.assert(!second.StateMetadata().Focus, "first request focused a sibling ID", nil)
			t.requireOK(two.RequestFocus(second.ID()))
			return two.Post(func() error {
				t.assert(first.StateMetadata().Focus && second.StateMetadata().Focus, "windows did not keep independent logical focus", nil)
				t.requireOK(one.RequestBlur())
				return one.Post(func() error {
					t.assert(!first.StateMetadata().Focus && second.StateMetadata().Focus, "blur affected the wrong window", nil)
					t.requireOK(one.RequestFocus(first.ID()))
					return one.Post(func() error {
						t.assert(first.StateMetadata().Focus, "previous ID could not be restored", nil)
						ran = true
						return app.Quit()
					})
				})
			})
		})
	}))
	t.assert(ran, "queued focus did not finish", nil)
	t.checkClosed(one)
	t.checkClosed(two)
}

func (t applicationTest) primaryClosePolicies() {
	for _, primaryFirst := range []bool{false, true} {
		var primary, sibling *weld.Window
		var pending atomic.Bool
		t.requireOK(weld.RunApp(func(app *weld.Application) error {
			if primaryFirst {
				primary = t.mustOpen(app, true)
				sibling = t.mustOpen(app, false)
			} else {
				sibling = t.mustOpen(app, false)
				primary = t.mustOpen(app, true)
			}
			t.requireOK(sibling.Post(func() error { return primary.Close() }))
			t.requireOK(sibling.Post(func() error { pending.Store(true); return nil }))
			return nil
		}))
		t.assert(!pending.Load(), "pending sibling work survived primary close", nil)
		t.checkClosed(primary)
		t.checkClosed(sibling)
	}
}

func (t applicationTest) failedPrimaryBuild() {
	wantBuild := errors.New("test application build error")
	var failedHandle, sibling, primary *weld.Window
	var siblingRan bool
	t.requireOK(weld.RunApp(func(app *weld.Application) error {
		sibling = t.mustOpen(app, false)
		escaped, err := app.NewWindow(t.options(true), func(w *weld.Window) (ui.Element, error) {
			failedHandle = w
			t.requireOK(w.RequestFocus("root"))
			t.requireOK(w.RequestBlur())
			t.requireOK(w.Post(func() error { panic("failed build ran queued work") }))
			return nil, wantBuild
		})
		t.requireError(err, "failed primary build")
		t.assert(escaped == nil, "failed primary build returned a handle", escaped)
		t.assert(errors.Is(err, wantBuild), "failed primary build error identity", err)
		t.checkClosed(failedHandle)
		primary = t.mustOpen(app, true)
		t.requireOK(sibling.Post(func() error { siblingRan = true; return primary.Close() }))
		return nil
	}))
	t.assert(siblingRan, "sibling work did not run after failed primary build", nil)
	t.checkClosed(failedHandle)
	t.checkClosed(sibling)
	t.checkClosed(primary)
}

func (t applicationTest) duplicatePrimary() {
	t.requireOK(weld.RunApp(func(app *weld.Application) error {
		primary := t.mustOpen(app, true)
		duplicate, err := t.open(app, true)
		t.requireError(err, "duplicate primary")
		t.assert(duplicate == nil, "duplicate primary returned a handle", duplicate)
		return primary.Close()
	}))
}

func (t applicationTest) staleHandles() {
	var stale, current *weld.Window
	t.requireOK(weld.RunApp(func(app *weld.Application) error {
		stale = t.mustOpen(app, true)
		return stale.Close()
	}))
	t.requireOK(weld.RunApp(func(app *weld.Application) error {
		current = t.mustOpen(app, true)
		t.checkClosed(stale)
		return current.Close()
	}))
	t.checkClosed(stale)
	t.checkClosed(current)
}

func (t applicationTest) futureDialogOwnership() {
	var original, sibling, replacement *weld.Window
	var completed, siblingRan, replacementRan bool
	t.requireOK(weld.RunApp(func(app *weld.Application) error {
		original = t.mustOpen(app, false)
		sibling = t.mustOpen(app, false)
		go func() {
			err := original.Post(func() error {
				completed = true
				t.requireOK(original.Close())
				return sibling.Post(func() error {
					var err error
					replacement, err = t.open(app, false)
					t.requireOK(err)
					lateResult := make(chan error, 1)
					go func() {
						lateResult <- original.Post(func() error { return nil })
					}()
					lateErr := <-lateResult
					t.assert(errors.Is(lateErr, weld.ErrWindowClosed), "late result through original handle", lateErr)
					return sibling.Post(func() error {
						siblingRan = true
						return replacement.Post(func() error {
							replacementRan = true
							return app.Quit()
						})
					})
				})
			})
			t.requireOK(err)
		}()
		return nil
	}))
	t.assert(completed, "simulated dialog completion did not reach original parent", nil)
	t.assert(siblingRan, "sibling did not continue after parent close", nil)
	t.assert(replacementRan, "replacement did not continue after late result", nil)
	t.checkClosed(original)
	t.checkClosed(sibling)
	t.checkClosed(replacement)
}

func (t applicationTest) constructionThreadAndRecursion() {
	var wrongThread, recursive *weld.Window
	var app *weld.Application
	t.requireOK(weld.RunApp(func(current *weld.Application) error {
		app = current
		primary := t.mustOpen(current, true)
		type result struct {
			window *weld.Window
			err    error
		}
		channel := make(chan result, 1)
		go func() {
			w, err := current.NewWindow(t.options(false), t.build("wrong-thread"))
			channel <- result{w, err}
		}()
		got := <-channel
		wrongThread = got.window
		t.requireError(got.err, "wrong-thread construction")
		t.assert(wrongThread == nil, "wrong-thread construction returned a handle", wrongThread)
		var err error
		recursive, err = current.NewWindow(t.options(false), func(*weld.Window) (ui.Element, error) {
			_, nestedErr := t.open(current, false)
			t.requireError(nestedErr, "recursive construction")
			return ui.NewColumn("recursive"), nil
		})
		t.requireOK(err)
		t.requireOK(recursive.Close())
		return primary.Close()
	}))
	outside, outsideErr := t.open(app, false)
	t.requireError(outsideErr, "out-of-callback construction")
	t.assert(outside == nil, "out-of-callback construction returned a handle", outside)
	t.assert(wrongThread == nil, "wrong-thread construction returned a handle", wrongThread)
	t.checkClosed(recursive)
}

func (t applicationTest) replaceClosingLastWindow() {
	var closing, replacement *weld.Window
	var replacementRan bool
	t.requireOK(weld.RunApp(func(app *weld.Application) error {
		closing = t.mustOpen(app, false)
		t.requireOK(closing.Post(func() error {
			t.requireOK(closing.Close())
			var err error
			replacement, err = t.open(app, false)
			t.requireOK(err)
			t.requireOK(replacement.Post(func() error {
				replacementRan = true
				return replacement.Close()
			}))
			return nil
		}))
		return nil
	}))
	t.assert(replacementRan, "replacement window did not run posted work", nil)
	t.checkClosed(closing)
	t.checkClosed(replacement)
}

func (t applicationTest) panicCleanup() {
	const panicValue = "test application panic"
	var first, second *weld.Window
	func() {
		defer func() {
			got := recover()
			t.assert(got == panicValue, "application panic identity", got)
		}()
		_ = weld.RunApp(func(app *weld.Application) error {
			first = t.mustOpen(app, false)
			second = t.mustOpen(app, false)
			return second.Post(func() error { panic(panicValue) })
		})
	}()
	t.checkClosed(first)
	t.checkClosed(second)
}

func (t applicationTest) runAppAndRunGuards() {
	t.requireOK(weld.RunApp(func(app *weld.Application) error {
		primary := t.mustOpen(app, true)
		err := weld.Run(t.options(false), t.build("run-during-run-app"))
		t.requireError(err, "Run during RunApp")
		err = weld.RunApp(func(*weld.Application) error { return nil })
		t.requireError(err, "reentrant RunApp")
		return primary.Close()
	}))
	var runHandle *weld.Window
	t.requireOK(weld.Run(t.options(false), func(w *weld.Window) (ui.Element, error) {
		runHandle = w
		err := weld.RunApp(func(*weld.Application) error { return nil })
		t.requireError(err, "RunApp during Run")
		err = weld.Run(t.options(false), t.build("nested-run"))
		t.requireError(err, "reentrant Run")
		t.requireOK(w.Post(w.Close))
		return ui.NewColumn("run"), nil
	}))
	t.checkClosed(runHandle)
}

func (t applicationTest) concurrentAndRepeatedQuit() {
	var quitWindow *weld.Window
	var quitApp *weld.Application
	t.requireOK(weld.RunApp(func(app *weld.Application) error {
		quitApp = app
		var err error
		quitWindow, err = t.open(app, true)
		t.requireOK(err)
		t.requireOK(quitApp.Quit())
		return quitApp.Quit()
	}))
	t.requireOK(quitApp.Quit())
	t.requireOK(quitWindow.Close())
	t.requireOK(weld.RunApp(func(app *weld.Application) error {
		var err error
		quitWindow, err = t.open(app, true)
		t.requireOK(err)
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
			t.requireOK(err)
		}
		return nil
	}))
	t.checkClosed(quitWindow)
}
