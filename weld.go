// Package weld runs retained UI trees in desktop windows. Construct elements
// with package ui, then use [Run] for one window or [RunApp] to manage multiple
// windows. Both entry points block until shutdown and must be called on the
// process startup thread; lock that thread in the application's init function.
//
// Build and widget callbacks run on the window thread. Keep UI state on that
// thread and use [Window.Post] to hand work back from other goroutines. Trees
// need stable, unique, nonempty IDs; replace a tree with [Window.SetRoot] from
// a Post callback. Window and Application handles do not keep the runtime
// alive after shutdown.
//
// Operations that enqueue work report admission errors separately from later
// runtime errors. Use errors.Is for exported sentinel errors. Desktop services
// such as pickers, notifications, accessibility, and the Linux tray depend on
// platform availability; successful admission does not guarantee presentation.
package weld

import (
	"errors"
	"fmt"
	"math"
	"runtime"
	"strings"
	"sync/atomic"
	"unicode/utf8"

	"github.com/metalgrid/weld/internal/mailbox"
	"github.com/metalgrid/weld/internal/window"
	"github.com/metalgrid/weld/ui"
)

// Backend selects the rendering backend at window startup.
type Backend string

const (
	// BackendAuto tries the GPU first and reports any startup fallback to the renderer.
	BackendAuto Backend = "auto"
	// BackendGPU requires the GPU backend and never falls back.
	BackendGPU Backend = "gpu"
	// BackendRenderer uses the SDL renderer without trying the GPU.
	BackendRenderer Backend = "renderer"
)

// Options configures one window.
type Options struct {
	// OnCloseRequest runs on the UI thread for native close, native Quit
	// and RequestClose. A nil handler accepts immediately. Close, Quit
	// and terminal failures bypass this handler.
	OnCloseRequest func(*CloseRequest) CloseDecision

	// Frameless requests a window without native decorations.
	Frameless bool
	// FixedSize disables user resizing. Do not combine it with size bounds.
	FixedSize bool
	// Fullscreen requests desktop fullscreen at startup. Width and Height
	// still specify the requested windowed size.
	Fullscreen bool
	// ReducedMotion disables CSS transitions and keyframe playback. Animated
	// images show their first frame while their playback clocks are suspended.
	ReducedMotion bool
	// Windowed size hints use logical pixels. Zero leaves an axis unbounded.
	// The compositor can assign a different size.
	MinWidth, MinHeight int
	MaxWidth, MaxHeight int

	// AppID sets the desktop identity for Run. In NewWindow, leave it empty
	// or repeat the ID supplied to RunAppWithOptions.
	AppID string
	// Icon requests a native window icon where the desktop supports one.
	// Zero images and images larger than 1024 pixels per axis keep the default.
	Icon ui.Image
	// Cursors overrides native shapes by resolved role, excluding CursorAuto.
	// Weld snapshots the map before build. Missing roles use system cursors.
	Cursors map[ui.Cursor]CursorImage

	Title         string   // UTF-8 window title; may be empty but must not contain NUL.
	Width, Height int      // Initial size in logical pixels; both must be positive and fit in int32.
	Backend       Backend  // The zero value means BackendAuto.
	Background    ui.Color // Opaque clear color; the zero value means opaque black.

	// AccessibilityName opts in to Linux AT-SPI with this application name.
	// Empty disables accessibility. A nonempty name must be UTF-8 without
	// NUL and at most 4096 bytes. An unavailable service is nonfatal.
	AccessibilityName string

	// Primary makes this window's closure end RunApp. At most one window may
	// be primary. Run always exits when its sole window closes.
	Primary bool

	// ImageCacheBytes is the per-window image cache budget in bytes.
	// Zero uses 64 MiB. Negative values are invalid.
	ImageCacheBytes int64

	// Fonts registers named fonts for this window. The runtime snapshots the
	// registry before starting the window's renderer.
	Fonts map[string]ui.Font

	// FontBytes limits the bytes of unique registered font data in this window.
	// Zero selects 64 MiB. Negative values are invalid.
	FontBytes int64
}

// Window is a handle to one window created by Run or Application.NewWindow.
// Except for SetRoot, its methods may be called from any goroutine, including
// during build and from a UI callback. The zero value is a closed window.
type Window struct {
	handle   *window.Handle
	backend  Backend
	fallback error
}

var (
	// ErrWindowClosed reports that the window no longer accepts work.
	ErrWindowClosed = mailbox.ErrClosed
	// ErrQueueFull reports that all 256 pending work slots are occupied.
	ErrQueueFull = mailbox.ErrFull
)

var running atomic.Bool

// Run starts one window and blocks until it closes or fails. Call Run directly
// from main on the process startup thread. Use runtime.LockOSThread in your
// application's init to keep main on that thread; Run's own lock only keeps the
// caller on its current thread. Do not initialize SDL separately while using Run.
// Concurrent or reentrant calls to Run or RunApp fail.
//
// Build runs once on the window thread after backend selection. It must return
// a non-nil root with stable, unique, nonempty IDs on the discovered input tree.
// Mutate UI state only on the window thread, in build, widget callbacks, or
// callbacks submitted through Post. Tree membership and IDs are fixed between
// calls to SetRoot. Panics from application code unwind through teardown and
// propagate.
func Run(options Options, build func(*Window) (ui.Element, error)) error {
	if err := options.validate(build == nil); err != nil {
		return err
	}
	return withRuntime(func() error {
		return window.Run(options.windowOptions(),
			func(h *window.Handle, backend string, fallback error) (ui.Element, error) {
				return build(options.bindWindow(h, backend, fallback))
			})
	})
}

func withRuntime(run func() error) error {
	if !running.CompareAndSwap(false, true) {
		return errors.New("weld: Run is already active")
	}
	defer running.Store(false)

	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	return run()
}

func (o Options) windowOptions() window.WindowOptions {
	o = o.withDefaults()
	return window.WindowOptions{
		InterceptNativeClose: o.OnCloseRequest != nil,
		Style: window.WindowStyle{
			Frameless: o.Frameless, FixedSize: o.FixedSize, Fullscreen: o.Fullscreen,
			MinWidth: int32(o.MinWidth), MinHeight: int32(o.MinHeight),
			MaxWidth: int32(o.MaxWidth), MaxHeight: int32(o.MaxHeight),
		},
		AppID: o.AppID, Icon: o.Icon, Cursors: o.cursorImages(),
		Title: o.Title, AccessibilityName: o.AccessibilityName,
		Width: int32(o.Width), Height: int32(o.Height), Backend: string(o.Backend),
		Background: o.Background, Primary: o.Primary, ImageCacheBytes: o.ImageCacheBytes,
		Fonts: o.Fonts, FontBytes: o.FontBytes, ReducedMotion: o.ReducedMotion,
	}
}

func (o Options) withDefaults() Options {
	if o.Backend == "" {
		o.Backend = BackendAuto
	}
	if o.Background == (ui.Color{}) {
		o.Background.A = 255
	}
	return o
}

func (o Options) validate(missingBuild bool) error {
	var errs []error
	if err := o.validateBranding(); err != nil {
		errs = append(errs, err)
	}
	if missingBuild {
		errs = append(errs, errors.New("weld: build callback is required"))
	}
	for _, dim := range []struct {
		name             string
		value, low, high int
	}{{"width", o.Width, o.MinWidth, o.MaxWidth}, {"height", o.Height, o.MinHeight, o.MaxHeight}} {
		switch {
		case dim.value <= 0 || dim.value > math.MaxInt32:
			errs = append(errs, fmt.Errorf("weld: %s must be between 1 and %d, got %d", dim.name, math.MaxInt32, dim.value))
		case dim.low < 0 || dim.low > math.MaxInt32 || dim.high < 0 || dim.high > math.MaxInt32 || dim.high != 0 && dim.low > dim.high:
			errs = append(errs, fmt.Errorf("weld: invalid %s bounds %d..%d", dim.name, dim.low, dim.high))
		case o.FixedSize && (dim.low != 0 || dim.high != 0):
			errs = append(errs, fmt.Errorf("weld: fixed size conflicts with %s bounds", dim.name))
		case dim.value < dim.low || dim.high != 0 && dim.value > dim.high:
			errs = append(errs, fmt.Errorf("weld: initial %s outside window bounds", dim.name))
		}
	}
	switch o.Backend {
	case "", BackendAuto, BackendGPU, BackendRenderer:
	default:
		errs = append(errs, fmt.Errorf("weld: unknown backend %q", o.Backend))
	}
	if strings.ContainsRune(o.Title, 0) || !utf8.ValidString(o.Title) {
		errs = append(errs, errors.New("weld: title must be UTF-8 without NUL"))
	}
	if err := window.ValidateAccessibilityName(o.AccessibilityName); err != nil {
		errs = append(errs, fmt.Errorf("weld: %w", err))
	}
	if o.Background != (ui.Color{}) && o.Background.A != 255 {
		errs = append(errs, errors.New("weld: background must be opaque"))
	}
	if o.ImageCacheBytes < 0 {
		errs = append(errs, fmt.Errorf("weld: image cache bytes must not be negative, got %d", o.ImageCacheBytes))
	}
	return errors.Join(errs...)
}

// Post queues a non-nil callback to run on the window thread, never inline.
// A successful callback invalidates layout and paint; a callback error ends the
// application and is returned by Run or RunApp. Use errors.Is to check for
// ErrWindowClosed (including the zero Window) or ErrQueueFull. The queue holds
// up to 256 unstarted items, including focus, fullscreen, and reduced-motion
// requests. If Post returns an error, the callback was not accepted.
// Close or failure discards unstarted callbacks, including callbacks posted
// during build that never reach the loop.
func (w *Window) Post(fn func() error) error {
	if w.handle == nil {
		return ErrWindowClosed
	}
	return w.handle.Post(fn)
}

// SetRoot synchronously replaces the window's retained tree. Call it only on
// the window thread from this window's Post callback, not during build or
// reentrantly during another SetRoot. The new tree must follow the same root
// and ID rules as build. A closed window returns ErrWindowClosed.
func (w *Window) SetRoot(root ui.Element) error {
	if w.handle == nil {
		return ErrWindowClosed
	}
	return w.handle.SetRoot(root)
}

// SetFullscreen queues a desktop fullscreen or windowed request. It shares
// Post's queue, ordering and admission errors. A native submission failure
// ends Run or RunApp. The compositor can delay or deny an accepted request.
func (w *Window) SetFullscreen(on bool) error {
	if w.handle == nil {
		return ErrWindowClosed
	}
	return w.handle.SetFullscreen(on)
}

// SetReducedMotion queues a window preference change. Enabling it finishes
// CSS transitions, stops keyframe playback, and suspends animated images while
// showing their first frame. Disabling it resumes eligible animated images but
// does not restart a cancelled CSS animation. The request shares [Window.Post]'s queue,
// ordering, and admission errors and is safe to call from any goroutine.
func (w *Window) SetReducedMotion(on bool) error {
	if w.handle == nil {
		return ErrWindowClosed
	}
	return w.handle.SetReducedMotion(on)
}

// Fullscreen reports the last native state observed by the window thread.
// It returns false for a closed window. A queued request does not change it.
func (w *Window) Fullscreen() bool { return w.handle != nil && w.handle.Fullscreen() }

// RequestFocus queues a logical keyboard focus change on the window thread.
// It shares Post's queue, ordering, and admission errors. A nil error means
// the request was queued, not that focus changed. Empty, missing, hidden, and
// disabled targets are skipped when the request runs. To restore focus, request
// the previous element's ID once it is eligible again. This does not activate
// the element or raise the window.
func (w *Window) RequestFocus(id ui.ID) error {
	if w.handle == nil {
		return ErrWindowClosed
	}
	return w.handle.RequestFocus(id)
}

// RequestBlur queues clearing logical keyboard focus on the window thread.
// It shares Post's queue, ordering, and admission errors. It does not change
// native window focus.
func (w *Window) RequestBlur() error {
	if w.handle == nil {
		return ErrWindowClosed
	}
	return w.handle.RequestBlur()
}

// Close requests graceful window closure and cancels all unstarted queued
// work. Closing a primary window also ends RunApp. Close does not wait
// for teardown. Repeated calls are safe; a failed wake may be retried.
func (w *Window) Close() error {
	if w.handle != nil {
		return w.handle.Close()
	}
	return nil
}

// Backend reports the actual backend selected at startup (never BackendAuto),
// or the empty string for a zero Window. It is safe to read after shutdown.
func (w *Window) Backend() Backend { return w.backend }

// FallbackReason returns the GPU startup error if BackendAuto selected the
// renderer, and nil otherwise. This cached result is safe to read after shutdown.
func (w *Window) FallbackReason() error { return w.fallback }
