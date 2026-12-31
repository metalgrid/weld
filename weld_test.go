package weld_test

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/metalgrid/weld"
	"github.com/metalgrid/weld/ui"
	"github.com/metalgrid/weld/ui/widget"
)

const runtimeChild = "weld-runtime-test-child"

func init() {
	if os.Args[0] == runtimeChild {
		runtime.LockOSThread()
	}
}

func TestMain(m *testing.M) {
	if os.Args[0] != runtimeChild {
		os.Exit(m.Run())
	}
	// TestMain, unlike a test function, runs on the startup goroutine.
	checkDummyRuntime()
 checkCloseRequests()
 checkDummyApplication()
	checkDummyCommands()
	fmt.Println("WELD_RUNTIME_OK")
	os.Exit(0)
}

func TestInvalidOptions(t *testing.T) {
	build := func(*weld.Window) (ui.Element, error) {
		t.Fatal("invalid options reached build")
		return nil, nil
	}
	for _, tc := range []struct {
		name   string
		modify func(*weld.Options)
		want   string
	}{
		{"zero width", func(o *weld.Options) { o.Width = 0 }, "width must be"},
		{"negative height", func(o *weld.Options) { o.Height = -1 }, "height must be"},
		{"negative minimum", func(o *weld.Options) { o.MinHeight = -1 }, "height bounds"},
		{"negative maximum", func(o *weld.Options) { o.MaxWidth = -1 }, "width bounds"},
		{"inverted limits", func(o *weld.Options) { o.MinWidth = 100; o.MaxWidth = 90 }, "width bounds"},
		{"outside minimum", func(o *weld.Options) { o.MinHeight = 65 }, "height outside"},
		{"outside maximum", func(o *weld.Options) { o.MaxWidth = 95; o.Fullscreen = true }, "width outside"},
		{"fixed with bounds", func(o *weld.Options) { o.FixedSize = true; o.MinWidth = 96 }, "fixed size"},
		{"negative image cache", func(o *weld.Options) { o.ImageCacheBytes = -1 }, "image cache bytes must not be negative"},
		{"unknown backend", func(o *weld.Options) { o.Backend = "gup" }, "unknown backend"},
		{"translucent clear", func(o *weld.Options) { o.Background = ui.Color{A: 120} }, "background must be opaque"},
		{"NUL in title", func(o *weld.Options) { o.Title = "a\x00b" }, "title must be UTF-8 without NUL"},
		{"invalid UTF-8", func(o *weld.Options) { o.Title = "\xff" }, "title must be UTF-8 without NUL"},
		{"NUL in accessibility name", func(o *weld.Options) { o.AccessibilityName = "a\x00b" }, "invalid accessibility application name"},
		{"invalid accessibility UTF-8", func(o *weld.Options) { o.AccessibilityName = "\xff" }, "invalid accessibility application name"},
		{"oversized accessibility name", func(o *weld.Options) { o.AccessibilityName = strings.Repeat("é", 2049) }, "invalid accessibility application name"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			o := weld.Options{Width: 96, Height: 64}
			tc.modify(&o)
			if err := weld.Run(o, build); err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("Run = %v; want error containing %q", err, tc.want)
			}
		})
	}
	if width, err := strconv.Atoi("2147483648"); err == nil {
		if err := weld.Run(weld.Options{Width: 96, Height: 64, MaxHeight: width}, build); err == nil || !strings.Contains(err.Error(), "height bounds") {
			t.Fatalf("overflowing bound: %v", err)
		}
		if err := weld.Run(weld.Options{Width: width, Height: 64}, build); err == nil || !strings.Contains(err.Error(), "width must be") {
			t.Fatalf("overflowing Run width = %v", err)
		}
	}
	if err := weld.Run(weld.Options{Width: 96, Height: 64}, nil); err == nil || !strings.Contains(err.Error(), "build callback is required") {
		t.Fatalf("Run with nil build = %v", err)
	}
}

func TestZeroWindow(t *testing.T) {
	var w weld.Window
	if w.Fullscreen() || !errors.Is(w.SetFullscreen(true), weld.ErrWindowClosed) {
		t.Fatal("zero window accepted fullscreen")
	}
	if err := w.SetReducedMotion(true); !errors.Is(err, weld.ErrWindowClosed) {
		t.Fatalf("zero Window.SetReducedMotion = %v; want ErrWindowClosed", err)
	}
	if err := w.Post(func() error { return nil }); !errors.Is(err, weld.ErrWindowClosed) {
		t.Fatalf("zero Window.Post = %v; want ErrWindowClosed", err)
	}
	if err := w.RequestFocus("root"); !errors.Is(err, weld.ErrWindowClosed) {
		t.Fatalf("zero Window.RequestFocus = %v; want ErrWindowClosed", err)
	}
	if err := w.RequestBlur(); !errors.Is(err, weld.ErrWindowClosed) {
		t.Fatalf("zero Window.RequestBlur = %v; want ErrWindowClosed", err)
	}
	if w.Backend() != "" || w.FallbackReason() != nil || w.Close() != nil {
		t.Fatal("zero Window is not closed")
	}
}

func TestDummyRuntime(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 15*time.Second)
	defer cancel()
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	cmd := exec.CommandContext(ctx, exe)
	cmd.Args[0] = runtimeChild
	private := t.TempDir()
	cmd.Env = append(os.Environ(), "SDL_VIDEODRIVER=dummy", "SDL_RENDER_DRIVER=software",
		"AT_SPI_BUS_ADDRESS=unix:path="+filepath.Join(private, "absent-atspi"),
		"DBUS_SESSION_BUS_ADDRESS=unix:path="+filepath.Join(private, "absent-session"))
	out, err := cmd.CombinedOutput()
	if err != nil || !strings.Contains(string(out), "WELD_RUNTIME_OK") {
		t.Fatalf("dummy runtime child: %v (context: %v)\n%s", err, ctx.Err(), out)
	}
	if !strings.Contains(string(out), "weld: auto backend fell back to renderer:") {
		t.Fatalf("auto fallback did not emit a diagnostic:\n%s", out)
	}
	if count := strings.Count(string(out), "weld: accessibility unavailable:"); count != 1 {
		t.Fatalf("want one accessibility diagnostic from the opted-in, attached window, got %d:\n%s", count, out)
	}
}

type paintProbe struct {
	*ui.Container
	painted chan struct{}
	onPaint func()
}

func (p *paintProbe) Paint(ctx *ui.PaintContext) {
	p.Container.Paint(ctx)
	if p.onPaint != nil {
		p.onPaint()
		p.onPaint = nil
	}
	if p.painted != nil {
		close(p.painted)
		p.painted = nil
	}
}

func checkDummyRuntime() {
	assert := func(ok bool, label string, got any) {
		if !ok {
			panic(fmt.Sprintf("%s: %v", label, got))
		}
	}
	requireOK := func(err error) { assert(err == nil, "unexpected error", err) }
	checkClosed := func(w *weld.Window) {
		assert(w != nil, "build did not publish a handle", w)
		err := w.Post(func() error { return nil })
		assert(errors.Is(err, weld.ErrWindowClosed), "closed Window.Post must return ErrWindowClosed", err)
		requireOK(w.Close())
	}
	unusedBuild := func(*weld.Window) (ui.Element, error) { panic("unexpected build") }
	opts := weld.Options{Title: "Weld lifecycle", Width: 160, Height: 100}

	requireOK(os.Setenv("SDL_VIDEODRIVER", "weld-invalid"))
	invalid := opts
	invalid.Height = 0
	err := weld.Run(invalid, unusedBuild)
	assert(err != nil && strings.Contains(err.Error(), "height must be"), "validation before native init", err)
	invalid = opts
	invalid.AccessibilityName = "bad\x00name"
	err = weld.Run(invalid, unusedBuild)
	assert(err != nil && strings.Contains(err.Error(), "invalid accessibility application name"), "accessibility validation before native init", err)
	invalid = opts
	invalid.FontBytes = -1
	err = weld.Run(invalid, unusedBuild)
	assert(err != nil && strings.Contains(strings.ToLower(err.Error()), "font"), "font budget validation before native init", err)
	err = weld.Run(opts, unusedBuild)
	assert(err != nil && strings.Contains(err.Error(), "initialize video"), "invalid driver startup", err)
	requireOK(os.Setenv("SDL_VIDEODRIVER", "dummy"))

	bounded := opts
	bounded.Backend = weld.BackendRenderer
	bounded.Fullscreen = true
	bounded.MinWidth, bounded.MaxHeight = 120, 200
	requireOK(weld.Run(bounded, func(w *weld.Window) (ui.Element, error) {
		assert(w.Fullscreen(), "initial desktop fullscreen", w.Fullscreen())
		requireOK(w.SetFullscreen(false))
		// The first paint can precede the native leave event.
		go func() {
			deadline := time.Now().Add(2 * time.Second)
			for w.Fullscreen() && time.Now().Before(deadline) {
				time.Sleep(time.Millisecond)
			}
			assert(!w.Fullscreen(), "fullscreen exit", w.Fullscreen())
			requireOK(w.Close())
		}()
		return ui.NewColumn("root"), nil
	}))
	opts.Backend = weld.BackendGPU
	err = weld.Run(opts, unusedBuild)
	assert(err != nil && strings.Contains(err.Error(), "gpu"), "strict GPU under dummy video", err)

	// Zero backend means auto. Closing during build must cancel pre-loop work.
	opts.Backend = ""
	opts.ImageCacheBytes = 1 << 30
	var handle *weld.Window
	requireOK(weld.Run(opts, func(w *weld.Window) (ui.Element, error) {
		handle = w
		assert(w.Backend() == weld.BackendRenderer && w.FallbackReason() != nil, "cached auto fallback during build", w.FallbackReason())
		err := weld.Run(opts, unusedBuild)
		assert(err != nil && strings.Contains(err.Error(), "already active"), "reentrant Run", err)
		unstarted := func() error { panic("queued callback ran after build-time Close") }
		for range 256 {
			requireOK(w.Post(unstarted))
		}
		err = w.Post(unstarted)
		assert(errors.Is(err, weld.ErrQueueFull), "full Window.Post must return ErrQueueFull", err)
		result := make(chan error, 1)
		go func() { result <- w.Close() }()
		requireOK(<-result)
		checkClosed(w)
		return ui.NewColumn("root"), nil
	}))
	checkClosed(handle)
	assert(handle.Backend() == weld.BackendRenderer && handle.FallbackReason() != nil, "cached auto fallback after shutdown", handle.FallbackReason())

	opts.Backend = weld.BackendRenderer
	opts.ImageCacheBytes = 0
	accessible := opts
	accessible.AccessibilityName = "Weld lifecycle test"
	wantBuild := errors.New("test build error")
	err = weld.Run(accessible, func(w *weld.Window) (ui.Element, error) {
		handle = w
		assert(w.Backend() == weld.BackendRenderer && w.FallbackReason() == nil, "explicit renderer", w.FallbackReason())
		assert(w.Post(nil) != nil, "nil callback accepted", nil)
		requireOK(w.Post(func() error { panic("queued callback ran after build error") }))
		return nil, wantBuild
	})
	assert(errors.Is(err, wantBuild), "build error identity", err)
	checkClosed(handle)

	err = weld.Run(accessible, func(w *weld.Window) (ui.Element, error) {
		handle = w
		var root *ui.Container
		return root, nil
	})
	assert(err != nil && strings.Contains(err.Error(), "nil element"), "typed nil root", err)
	checkClosed(handle)

	// The private bus address is unavailable. The attached window must still
	// draw, run its callbacks and release its handle normally.
	paintedWithNoService := false
	requireOK(weld.Run(accessible, func(w *weld.Window) (ui.Element, error) {
		handle = w
		return &paintProbe{Container: ui.NewColumn("root"), onPaint: func() {
			paintedWithNoService = true
			requireOK(w.Post(w.Close))
		}}, nil
	}))
	assert(paintedWithNoService, "unavailable accessibility service interrupted drawing", nil)
	checkClosed(handle)

	// Start a worker after the first Paint. Paint does not certify presentation.
	// The posted callback updates a widget then returns an error to Run.
	wantCallback := errors.New("test callback error")
	var delivered bool
	err = weld.Run(opts, func(w *weld.Window) (ui.Element, error) {
		handle = w
		label := widget.NewLabel("label", "First frame", widget.DefaultStyle())
		painted := make(chan struct{})
		go func() {
			<-painted
			err := weld.Run(opts, unusedBuild)
			assert(err != nil && strings.Contains(err.Error(), "already active"), "concurrent Run", err)
			requireOK(w.Post(func() error {
				label.SetText("Window thread")
				delivered = true
				return wantCallback
			}))
		}()
		return &paintProbe{Container: ui.NewColumn("root", label), painted: painted}, nil
	})
	assert(delivered && errors.Is(err, wantCallback), "cross-goroutine callback error identity", err)
	checkClosed(handle)

	const wantPanic = "test build panic"
	func() {
		defer func() {
			got := recover()
			assert(got == wantPanic, "panic identity", got)
		}()
		_ = weld.Run(opts, func(w *weld.Window) (ui.Element, error) {
			handle = w
			requireOK(w.Post(func() error { panic("queued callback ran after build panic") }))
			panic(wantPanic)
		})
	}()
	checkClosed(handle)

	// Another successful startup proves SDL ownership was released. Race
	// producers against Close while the loop is inside a started callback.
	requireOK(weld.Run(opts, func(w *weld.Window) (ui.Element, error) {
		handle = w
		return ui.NewColumn("root"), w.Post(func() error {
			var workers sync.WaitGroup
			start := make(chan struct{})
			for range 4 {
				workers.Go(func() {
					<-start
					// Close may reject this post or cancel it after accepting it.
					_ = w.Post(func() error { panic("unstarted callback ran after Close") })
				})
			}
			workers.Go(func() {
				<-start
				requireOK(w.Close())
			})
			close(start)
			workers.Wait()
			return nil
		})
	}))
	checkClosed(handle)
}
