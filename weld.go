// Package weld runs a single retained UI tree in a desktop window.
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
	Title         string   // UTF-8 window title; may be empty but must not contain NUL.
	Width, Height int      // Initial size in logical pixels; both must be positive and fit in int32.
	Backend       Backend  // The zero value means BackendAuto.
	Background    ui.Color // Opaque clear color; the zero value means opaque black.

	// AccessibilityName opts in to Linux AT-SPI with this application name.
	// Empty disables accessibility. A nonempty name must be UTF-8 without
	// NUL and at most 4096 bytes. An unavailable service is nonfatal.
	AccessibilityName string
}

// Window is a handle to one invocation of Run. Its methods may be called from
// any goroutine, including during build and from a UI callback. The zero value
// is a closed window.
type Window struct {
	handle   *window.Handle
	backend  Backend
	fallback error
}

var (
	// ErrWindowClosed reports that the window no longer accepts posted callbacks.
	ErrWindowClosed = mailbox.ErrClosed
	// ErrQueueFull reports that all 256 pending callback slots are occupied.
	ErrQueueFull = mailbox.ErrFull
)

var running atomic.Bool

// Run starts one window and blocks until it closes or fails. Call Run directly
// from main on the process startup thread. Use runtime.LockOSThread in your
// application's init to keep main on that thread; Run's own lock only keeps the
// caller on its current thread. Do not initialize SDL separately while using Run.
// Concurrent or reentrant calls fail without starting a second window.
//
// Build runs once on the window thread after backend selection. It must return
// a non-nil root with stable, unique, nonempty IDs on the discovered input tree.
// Mutate UI state only on the window thread, in build, widget callbacks, or
// callbacks submitted through Post. Tree membership and IDs are fixed for the
// run. Panics from application code unwind through teardown and propagate.
func Run(options Options, build func(*Window) (ui.Element, error)) error {
	if err := options.validate(build == nil); err != nil {
		return err
	}
	if !running.CompareAndSwap(false, true) {
		return errors.New("weld: Run is already active")
	}
	defer running.Store(false)

	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	if options.Backend == "" {
		options.Backend = BackendAuto
	}
	if options.Background == (ui.Color{}) {
		options.Background.A = 255
	}

	return window.Run(options.Title, options.AccessibilityName, int32(options.Width), int32(options.Height), string(options.Backend), options.Background,
		func(h *window.Handle, backend string, fallback error) (ui.Element, error) {
			return build(&Window{handle: h, backend: Backend(backend), fallback: fallback})
		})
}

func (o Options) validate(missingBuild bool) error {
	var errs []error
	if missingBuild {
		errs = append(errs, errors.New("weld: build callback is required"))
	}
	for _, dim := range []struct {
		name  string
		value int
	}{{"width", o.Width}, {"height", o.Height}} {
		if dim.value <= 0 || dim.value > math.MaxInt32 {
			errs = append(errs, fmt.Errorf("weld: %s must be between 1 and %d, got %d", dim.name, math.MaxInt32, dim.value))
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
	return errors.Join(errs...)
}

// Post queues a non-nil callback to run on the window thread, never inline.
// A successful callback invalidates layout and paint; a callback error ends Run
// and is returned by it. Use errors.Is to check for ErrWindowClosed (including
// the zero Window) or ErrQueueFull. The queue holds up to 256 callbacks that
// have not yet started. If Post returns an error, the callback was not accepted.
// Close or failure discards unstarted callbacks, including callbacks posted
// during build that never reach the loop.
func (w *Window) Post(fn func() error) error {
	if w.handle == nil {
		return ErrWindowClosed
	}
	return w.handle.Post(fn)
}

// Close requests a graceful exit and cancels all unstarted posted callbacks.
// It does not wait for Run to return. Repeated calls are safe; if waking the
// loop fails, Close returns an error and may be retried.
func (w *Window) Close() error {
	if w.handle != nil {
		return w.handle.Close()
	}
	return nil
}

// Backend reports the actual backend selected at startup (never BackendAuto),
// or the empty string for a zero Window. It is safe to read after Run exits.
func (w *Window) Backend() Backend { return w.backend }

// FallbackReason returns the GPU startup error if BackendAuto selected the
// renderer, and nil otherwise. This cached result is safe to read after Run exits.
func (w *Window) FallbackReason() error { return w.fallback }
