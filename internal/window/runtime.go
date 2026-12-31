package window

import (
	"errors"
	"fmt"
	"os"
	"runtime"
	"sync/atomic"

	"github.com/jupiterrider/purego-sdl3/sdl"
	"github.com/metalgrid/weld/internal/mailbox"
	"github.com/metalgrid/weld/internal/sdl3"
	"github.com/metalgrid/weld/internal/semantics"
	"github.com/metalgrid/weld/ui"
)

// Handle lets concurrent producers reach a running window without keeping its
// tree or platform alive after shutdown.
type Handle struct {
	core atomic.Pointer[window]
}

func (h *Handle) Post(fn func() error) error {
	if core := h.core.Load(); core != nil {
		return core.Post(fn)
	}
	return mailbox.ErrClosed
}

// SetRoot admits a synchronous root replacement from the window's Post callback.
func (h *Handle) SetRoot(root ui.Element) error {
	core := h.core.Load()
	if core == nil || !core.mailbox.Claim() {
		return mailbox.ErrClosed
	}
	// Only the SDL main thread may read or change the callback scope.
	if !sdl.IsMainThread() || !core.postAllowsSetRoot {
		return errors.New("window: SetRoot requires its window's Post callback on the UI thread")
	}
	// Discovery and retirement call element code synchronously. Do not let
	// those callbacks start a second replacement in the same window.
	core.postAllowsSetRoot = false
	defer func() { core.postAllowsSetRoot = true }()
	return core.replaceRoot(root)
}

// SetFullscreen submits a request on the owning thread, without waiting
// for the compositor or predicting the outcome from the requested state.
func (h *Handle) SetFullscreen(on bool) error {
	w := h.core.Load()
	if w == nil {
		return mailbox.ErrClosed
	}
	return w.mailbox.Post(func() error {
		if err := w.platform.SetFullscreen(on); err != nil {
			return fmt.Errorf("window: set fullscreen: %w", err)
		}
		return nil
	})
}

// SetReducedMotion queues the preference change on the owning thread.
func (h *Handle) SetReducedMotion(on bool) error {
	w := h.core.Load()
	if w == nil {
		return mailbox.ErrClosed
	}
	return w.mailbox.Post(func() error {
		w.setReducedMotion(on)
		return nil
	})
}

// Fullscreen never accesses native window state from a worker thread.
func (h *Handle) Fullscreen() bool {
	w := h.core.Load()
	return w != nil && w.mailbox.Claim() && w.fullscreen.Load()
}

func (h *Handle) RequestFocus(id ui.ID) error {
	if core := h.core.Load(); core != nil {
		return core.mailbox.Post(func() error { return core.applyFocusRequest(id, false) })
	}
	return mailbox.ErrClosed
}

func (h *Handle) RequestBlur() error {
	if core := h.core.Load(); core != nil {
		return core.mailbox.Post(func() error { return core.applyFocusRequest("", true) })
	}
	return mailbox.ErrClosed
}

func (h *Handle) Close() error {
	if core := h.core.Load(); core != nil {
		return core.Close()
	}
	return nil
}

// Run adapts the retained window to SDL on the caller's locked startup thread.
// The public entry point validates options before calling this adapter.
func Run(options WindowOptions, build func(*Handle, string, error) (ui.Element, error)) (err error) {
	if err := checkStartupThread("Run"); err != nil {
		return err
	}
	native, err := sdl3.NewPlatformWithOptions(options.platformOptions())
	if err != nil {
		return fmt.Errorf("window: create platform: %w", err)
	}
	defer func() { err = errors.Join(err, native.Close()) }()

	selected, reason := reportBackend(native)
	accessibility := accessibilityOptions{name: options.AccessibilityName, title: options.Title, open: openAccessibilityTransport}
	return runWindow(native, options.Background, accessibility, func(h *Handle) (ui.Element, error) {
		w := h.core.Load()
		w.notifications.id = options.AppID
		w.motion.reduced = options.ReducedMotion
		return build(h, selected, reason)
	})
}

// SDL can identify the process main thread before video init on macOS.
// Elsewhere the thread that initializes video becomes the SDL main thread.
func checkStartupThread(entry string) error {
	if runtime.GOOS == "darwin" && !sdl.IsMainThread() {
		return fmt.Errorf("window: %s must be called on the process main thread", entry)
	}
	return nil
}

func reportBackend(p *sdl3.Platform) (selected string, fallback error) {
	selected, fallback = string(p.Backend()), p.FallbackReason()
	if fallback != nil {
		fmt.Fprintf(os.Stderr, "weld: auto backend fell back to %s: %v\n", selected, fallback)
	}
	return selected, fallback
}

func runWindow(p platform, background ui.Color, accessibility accessibilityOptions, build func(*Handle) (ui.Element, error)) error {
	core := newWindowCore(p)
	core.notifications = &notificationGroup{}
	core.background = background
	if accessibility.name != "" {
		core.a11y = &windowAccessibility{options: accessibility, handoff: semantics.NewActionHandoff(p.Wake)}
	}
	h := &Handle{}
	h.core.Store(core)
	defer func() {
		// Stop also covers build/discovery failures, when the loop's own
		// cleanup has not been installed. It synchronizes with in-flight wakes
		// before the caller destroys SDL. A producer racing with detachment
		// either sees nil or finds a stopped mailbox.
		core.mailbox.Stop()
		core.picker.stop()
		core.notifications.stop(nil)
		core.notifications.workers.Wait()
		core.deadlines.Close()
		if core.a11y != nil && !core.ran {
			core.a11y.stopActions()
		}
		h.core.Store(nil)
	}()

	root, err := build(h)
	if err != nil {
		return fmt.Errorf("window: build: %w", err)
	}
	if err := core.attachRoot(root); err != nil {
		return err
	}
	return core.run()
}
