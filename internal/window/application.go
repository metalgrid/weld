package window

import (
	"errors"
	"fmt"
	"sync"
	"sync/atomic"
	"time"

	"github.com/metalgrid/weld/internal/sdl3"
	"github.com/metalgrid/weld/internal/semantics"
	"github.com/metalgrid/weld/internal/shortcut"
	"github.com/metalgrid/weld/internal/tray"
	"github.com/metalgrid/weld/ui"
)

// applicationPlatform is one window owned by an application session. Each
// open must return a distinct platform pointer, used for event identity. Close
// must not close the session. The opener owns its partial resources on error.
type applicationPlatform interface {
	platform
	Close() error
}

type applicationWindowOptions struct {
	style             WindowStyle
	icon              ui.Image
	cursors           map[ui.Cursor]CursorImage
	primary           bool
	reducedMotion     bool
	background        ui.Color
	title             string
	accessibilityName string
	width, height     int32
	backend           sdl3.Backend
	imageCacheBytes   int64
	fonts             map[string]ui.Font
	fontBytes         int64
}

type applicationState uint8

const (
	applicationIdle applicationState = iota
	applicationActive
	applicationStopping
	applicationStopped
)

// application owns the retained windows, not the native session or event queue.
// Only Quit and handle methods may be called off the UI thread; newWindow
// checks thread ownership before touching any UI-thread-only state.
type application struct {
	commands shortcut.Registry
	mu       sync.Mutex
	state    applicationState
	windows  map[*Handle]*applicationWindow
	closing  map[*applicationWindow]struct{}
	primary  *applicationWindow

	// These flags belong to the UI thread. The shared wake can be called from
	// any thread and must not wait for, or call back into, the application.
	hadWindow         bool
	tray              *traySession
	trayRevision      uint32
	trayLastID        int32
	trayWorkers       sync.WaitGroup
	notifications     notificationGroup
	notificationQueue *applicationMailbox
	startTray         func(*traySession, *tray.Config)
	trayNow           func() time.Time

	voting      bool
	inTurn      bool
	building    bool
	dispatching *window
	reaping     bool
	onThread    func() bool
	wake        func() error
	open        func(applicationWindowOptions) (applicationPlatform, error)
	openFailure error // A terminal device failure, even if the caller ignores the open error.

	accessibility applicationAccessibility
	drag          dragState

	// Only the UI thread adds or removes entries in these dispatcher indexes.
	sharedWake *applicationWake
	targets    map[applicationPlatform]*applicationWindow
	live       []*applicationWindow
}

// applicationWindow tracks lifetime independently of the platform's native
// ID. The handle can outlive both without keeping either alive.
type applicationWindow struct {
	app      *application
	handle   *Handle
	core     *window
	platform applicationPlatform

	// The application mutex protects these flags, including during build.
	committed bool
	closing   bool

	// Scheduling state belongs to the UI thread.
	queue         *applicationMailbox
	slot          int
	retryAt       time.Time
	probeFrame    bool
	pendingAction semantics.PendingAction

	// Action admission publishes its wake generation from the producer.
	actionGeneration atomic.Uint64
}

func newApplication(open func(applicationWindowOptions) (applicationPlatform, error), wake func() error, onThread func() bool) *application {
	return &application{
		open: open, wake: wake, onThread: onThread,
		windows: make(map[*Handle]*applicationWindow), closing: make(map[*applicationWindow]struct{}),
	}
}

// run gives an outer dispatcher ownership of event processing after setup. It
// is called once on the locked UI thread; the caller owns session teardown and
// must keep wake valid until run returns. A dispatcher exits on !running(),
// global quit, or error, and returns errors from its calls into the application.
func (a *application) run(setup, dispatch func() error) (err error) {
	if !a.onThread() {
		return errors.New("window: application must run on the UI thread")
	}
	a.mu.Lock()
	if a.state != applicationIdle {
		a.mu.Unlock()
		return errors.New("window: application already run")
	}
	a.state = applicationActive
	a.mu.Unlock()
	defer func() {
		if p := recover(); p != nil {
			defer panic(p) // Cleanup must not replace the application panic.
		}
		// A callback's custom Is method must not suppress the stored failure.
		err = errors.Join(err, a.shutdown(), a.openFailure)
	}()

	if err := a.turn(setup); err != nil {
		return fmt.Errorf("window: application setup: %w", err)
	}
	if a.running() {
		return dispatch()
	}
	return nil
}

// turn bounds a setup or UI dispatch. It settles closes only after the user
// code returns, so a callback can replace the last ordinary window. A shared
// wake with no window work still needs a turn to settle requested closes.
func (a *application) turn(fn func() error) error {
	if a.inTurn || a.reaping {
		return errors.New("window: recursive application dispatch")
	}
	if !a.running() {
		return nil
	}
	err := func() error {
		a.inTurn = true
		defer func() { a.inTurn = false }()
		return fn()
	}()
	if err != nil {
		return err
	}
	return a.reap()
}

func (a *application) running() bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.state == applicationActive
}

// newWindow builds and attaches a tree before publishing the entry for
// dispatch. Close during construction only affects the provisional entry until
// commit; on failure the mailbox is stopped and no primary role is reserved.
func (a *application) newWindow(options applicationWindowOptions, build func(*Handle) (ui.Element, error)) (handle *Handle, err error) {
	a.mu.Lock()
	if a.state >= applicationStopping {
		a.mu.Unlock()
		return nil, errors.New("window: application is shutting down")
	}
	// Do not query SDL's thread ownership after shutdown releases the session.
	onThread, hasPrimary := a.onThread(), a.primary != nil
	a.mu.Unlock()
	if !onThread {
		return nil, errors.New("window: new window must be called on the UI thread")
	}
	if a.voting {
		return nil, errors.New("window: native quit decision pending")
	}
	if a.building {
		return nil, errors.New("window: recursive window build")
	}
	if !a.inTurn {
		return nil, errors.New("window: new window requires setup or callback")
	}
	if options.primary && hasPrimary {
		return nil, errors.New("window: application primary already exists")
	}
	if build == nil {
		return nil, errors.New("window: build callback is required")
	}
	if err := a.accessibility.checkName(options.accessibilityName); err != nil {
		return nil, err
	}
	a.building = true
	defer func() { a.building = false }()
	// A Post can open another window. Suspend replacement on the outer
	// window until the nested build and discovery have both finished.
	if w := a.dispatching; w != nil && w.postAllowsSetRoot {
		w.postAllowsSetRoot = false
		defer func() { w.postAllowsSetRoot = true }()
	}

	p, err := a.open(options)
	if err != nil {
		failure := fmt.Errorf("window: open platform: %w", err)
		if errors.Is(err, sdl3.ErrGPUDeviceFailed) {
			a.openFailure = failure
			a.mu.Lock()
			a.stopLocked()
			a.mu.Unlock()
		}
		return nil, failure
	}
	if isNil(p) {
		return nil, errors.New("window: missing application platform")
	}
	entry := &applicationWindow{app: a, platform: p, handle: &Handle{}}
	if a.sharedWake != nil {
		entry.queue = &applicationMailbox{wake: a.sharedWake}
		entry.core = newWindowWithMailbox(p, entry.queue)
	} else {
		entry.core = newWindowCore(p)
	}
	if options.background != (ui.Color{}) {
		entry.core.background = options.background
	}
	entry.core.motion.reduced = options.reducedMotion
	entry.core.notifications = &a.notifications
	entry.core.drags = &a.drag
	entry.core.appCommands = &a.commands
	entry.core.closeRequest = entry.requestClose
	entry.core.guard.entry = entry
	entry.prepareAccessibility(options)
	entry.handle.core.Store(entry.core)
	defer func() {
		if handle != nil {
			return
		}
		if p := recover(); p != nil {
			defer panic(p)
		}
		a.mu.Lock()
		a.detachLocked(entry)
		a.mu.Unlock()
		err = errors.Join(err, entry.dispose())
	}()

	a.mu.Lock()
	if a.state != applicationActive {
		a.mu.Unlock()
		return nil, errors.New("window: application is shutting down")
	}
	a.windows[entry.handle] = entry
	a.mu.Unlock()

	root, err := build(entry.handle)
	if err != nil {
		return nil, fmt.Errorf("window: build: %w", err)
	}
	if err := entry.core.attachRoot(root); err != nil {
		return nil, err
	}
	initial, err := entry.initialAccessibility(options.title)
	if err != nil {
		return nil, err
	}

	a.mu.Lock()
	if a.state != applicationActive {
		a.mu.Unlock()
		return nil, errors.New("window: application is shutting down")
	}
	entry.committed = true
	a.hadWindow = true
	if a.sharedWake != nil {
		a.targets[p] = entry
		entry.slot = len(a.live)
		a.live = append(a.live, entry)
	}
	if options.primary {
		a.primary = entry
		if entry.closing {
			a.stopLocked()
		}
	}
	startAccessibility := a.state == applicationActive
	a.mu.Unlock()
	// Startup may use a service. Never hold the lifecycle lock across it.
	if startAccessibility {
		a.accessibility.commit(entry, initial)
	}
	return entry.handle, nil
}

// Quit asks the dispatcher to end the application. A failed wake changes no
// state and may be retried. Once accepted, no new mailbox work is admitted.
func (a *application) Quit() error {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.state != applicationActive {
		return nil
	}
	// Keep the dispatcher from observing the state until the wake succeeds.
	if err := a.wake(); err != nil {
		return fmt.Errorf("window: wake after quit: %w", err)
	}
	a.stopLocked()
	return nil
}

func (entry *applicationWindow) requestClose() error {
	a := entry.app
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.state != applicationActive || entry.closing {
		return nil
	}
	if err := entry.core.mailbox.Close(); err != nil {
		return err
	}
	a.enqueueCloseLocked(entry)
	if a.primary == entry {
		a.stopLocked()
	}
	return nil
}

// nativeClose handles a dispatcher-owned close event without another wake.
// Unknown, provisional, and detached handles cannot affect the application.
func (a *application) nativeClose(handle *Handle) error {
	return a.dispatchWindow(handle, func(w *window) error { return w.askClose(CloseNative) })
}

// dispatchWindow routes one targeted input, frame or wake turn to a live
// committed window. Closing a window may stop a mailbox drain mid-batch.
func (a *application) dispatchWindow(handle *Handle, dispatch func(*window) error) error {
	return a.turn(func() error {
		a.mu.Lock()
		entry := a.windows[handle]
		live := a.state == applicationActive && entry != nil && entry.committed && !entry.closing
		a.mu.Unlock()
		if !live {
			return nil
		}
		a.dispatching = entry.core
		defer func() { a.dispatching = nil }()
		err := dispatch(entry.core)
		// Only the internal close signal is graceful; a callback may return
		// an error that matches it through wrapping or a custom Is method.
		if err == errCloseRequested {
			return nil
		}
		return err
	})
}

func (a *application) enqueueCloseLocked(entry *applicationWindow) {
	entry.closing = true
	a.closing[entry] = struct{}{}
	entry.stopAccessibility()
}

func (a *application) stopLocked() {
	a.state = applicationStopping
	if a.notificationQueue != nil {
		a.notificationQueue.Stop()
	}
	for _, entry := range a.windows {
		if !entry.closing {
			a.enqueueCloseLocked(entry)
			entry.core.mailbox.Stop()
		}
	}
}

func (a *application) shutdown() (err error) {
	a.mu.Lock()
	a.stopLocked()
	a.state = applicationStopped
	a.mu.Unlock()
	defer func() { err = a.reap() }()
	a.notifications.stop(nil)
	a.notifications.workers.Wait()
	a.removeTray()
	a.trayWorkers.Wait()
	a.accessibility.close()
	return nil
}

// reap detaches all selected handles and retires their accessibility subtrees
// before UI cleanup. A cleanup handler can call a handle method or panic
// without leaking sibling windows.
// Cleanup is not a dispatch callback and cannot start another turn.
func (a *application) reap() (err error) {
	a.reaping = true
	defer func() { a.reaping = false }()
	var detached bool
	a.mu.Lock()
	a.settleQuit()
	for entry := range a.closing {
		a.detachLocked(entry)
		detached = true
		defer func() { err = errors.Join(err, entry.dispose()) }()
	}
	if a.state == applicationActive && !a.keepTray() && len(a.windows) == 0 {
		a.state = applicationStopping
	}
	a.mu.Unlock()
	if detached {
		a.accessibility.retireDetached()
	}
	return nil
}

func (a *application) detachLocked(entry *applicationWindow) {
	entry.closing = true
	entry.core.mailbox.Stop()
	entry.core.deadlines.Close()
	entry.stopAccessibility()
	entry.handle.core.Store(nil)
	delete(a.windows, entry.handle)
	delete(a.closing, entry)
	if a.sharedWake != nil && entry.committed {
		delete(a.targets, entry.platform)
		last := len(a.live) - 1
		a.live[last].slot = entry.slot
		a.live[entry.slot] = a.live[last]
		a.live[last] = nil
		a.live = a.live[:last]
	}
	if a.primary == entry {
		a.primary = nil
	}
}

func (entry *applicationWindow) dispose() (err error) {
	w := entry.core
	defer w.clearMotion()
	defer w.freezeImages()
	w.picker.stop()
	w.notifications.stop(w)
	defer func() { err = errors.Join(err, entry.platform.Close()) }()
	defer func() {
		err = errors.Join(err, w.setTextInput(ui.TextInputIntent{}), w.syncTextInputArea(nil))
	}()
	w.cancelDrag()
	w.pointerDown = false
	defer w.mountOverlays(nil)
	w.router.Stop()
	return nil
}
