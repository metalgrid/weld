// Package window runs retained element trees on a caller-owned window thread.
package window

import (
	"errors"
	"fmt"
	"reflect"
	"sync"
	"sync/atomic"
	"time"

	"github.com/metalgrid/weld/internal/caret"
	"github.com/metalgrid/weld/internal/editor"
	"github.com/metalgrid/weld/internal/ime"
	"github.com/metalgrid/weld/internal/mailbox"
	"github.com/metalgrid/weld/internal/motion"
	"github.com/metalgrid/weld/internal/runloop"
	"github.com/metalgrid/weld/internal/sdl3"
	"github.com/metalgrid/weld/internal/semantics"
	"github.com/metalgrid/weld/internal/shortcut"
	"github.com/metalgrid/weld/internal/tablesem"
	"github.com/metalgrid/weld/ui"
)

// Only Wake may be called off the window thread. It must notify the event
// source without waiting for the UI thread or calling into the mailbox.
type platform interface {
	runloop.EventSource
	Wake() error
	Fullscreen() bool
	SetFullscreen(bool) error
	FrameSize() (ui.Size, error)
	MeasureText(string, string, float32) (ui.Size, error)
	ShapeText(string, string, float32) (ui.TextGeometry, error)
	DrawFrame(ui.Color, []ui.PaintCommand, bool) (sdl3.FrameResult, error)
	SetTextInput(ui.TextInputIntent) error
	SyncTextInputArea(*ui.PaintContext) error
}

var _ platform = (*sdl3.Platform)(nil)

var errCloseRequested = errors.New("window: close requested")

// A cleanup handler may start a new interaction, but it must eventually settle.
const maxInputCleanupPasses = 32

type windowMailbox interface {
	PostClose(func() error) error
	CancelClose()
	PostCompletion(func() error) error
	Post(func() error) error
	Close() error
	Stop()
	Drain() (quit bool, err error)
	Claim() bool
}

type window struct {
	guard         closeState
	fullscreen    atomic.Bool
	picker        pickerState
	notifications *notificationGroup
	platform      platform
	mailbox       windowMailbox
	root          ui.Element
	router        ui.Router
	layers        overlayState
	background    ui.Color
	a11y          *windowAccessibility // Set before the handle is shared, then fixed for the run.
	commands      shortcut.Registry
	appCommands   *shortcut.Registry // Shared by RunApp windows only.
	scopeMu       sync.RWMutex
	scopes        map[ui.ID]*shortcut.Registry

	// An application installs its close policy before sharing the handle.
	closeRequest func() error

	// Only the window thread may read or change the Post callback scope.
	postAllowsSetRoot bool

	// The optional predicate supports callers of the explicit registration path.
	eligible func(ui.ID) bool
	input    inputTree
	filter   func(ui.ID) bool

	revealedFocus editor.FocusRevision

	deadlines      runloop.Deadlines
	motion         motionState
	images         imagePlaybackState
	blink          runloop.Blink
	tableDraft     uint64
	caretOwner     ui.ID // Last synchronized keyboard-focused text input owner.
	textInputMode  ui.TextInputMode
	textAreaDirty  bool // The native session changed before its area could be painted.
	ran            bool
	dirty          bool
	layoutDirty    bool
	frameHidden    bool
	heldActivation activationKeys
	heldContext    contextKeys
	viewport       ui.Size
	pointerDown    bool // An accepted native down still awaiting an up.
	pointerButton  sdl3.PointerButton
	gesture        *dragGesture // A press that originated here.
	drags          *dragState   // Shared by the application's windows, or private to Run.

	preeditOwner   ui.ID // The native session with preedit delivered to logical focus.
	preeditHandled bool  // Only editors that accepted preedit need cancellation on hide.
}

// newWindow retains the caller's tree and discovers input IDs from root.
// A nonempty explicit list keeps the private manual registration path available
// for callers that manage eligibility themselves. The installed root owns
// layout, paint and hit testing.
func newWindow(p platform, root ui.Element, descendants ...ui.Element) (*window, error) {
	if isNil(p) {
		return nil, errors.New("window: missing platform")
	}
	w := newWindowCore(p)
	if err := w.attachRoot(root, descendants...); err != nil {
		return nil, err
	}
	return w, nil
}

// Creating the mailbox separately lets the build callback queue work before
// there is a tree. The loop starts only after the root has been attached.
func newWindowCore(p platform) *window {
	return newWindowWithMailbox(p, mailbox.New(p.Wake))
}

func newWindowWithMailbox(p platform, queue windowMailbox) *window {
	w := &window{
		platform: p, mailbox: queue, background: ui.Color{A: 255},
		dirty: true, layoutDirty: true, drags: &dragState{},
	}
	w.fullscreen.Store(p.Fullscreen())
	return w
}

func (w *window) attachRoot(root ui.Element, descendants ...ui.Element) error {
	w.root = root
	w.revealedFocus = 0
	w.input = inputTree{ids: make(map[ui.ID]int, 1+len(descendants))}
	if len(descendants) == 0 {
		if err := w.input.discover(&w.router, root, 0); err != nil {
			return fmt.Errorf("window: register root: %w", err)
		}
	} else {
		if err := w.input.add(&w.router, root, true); err != nil {
			return fmt.Errorf("window: register root: %w", err)
		}
		for _, element := range descendants {
			if err := w.input.add(&w.router, element, true); err != nil {
				return fmt.Errorf("window: register descendant: %w", err)
			}
		}
	}
	w.input.yield = w.input.visit
	w.filter = w.targetEligible
	if err := w.validateOverlayOwner(root); err != nil {
		return err
	}
	w.mountOverlays(root)
	if err := w.reconcileInput(); err != nil {
		w.mountOverlays(nil)
		return err
	}
	return nil
}

func isNil(value any) bool {
	switch v := reflect.ValueOf(value); v.Kind() {
	case reflect.Invalid:
		return true
	case reflect.Chan, reflect.Func, reflect.Map, reflect.Pointer, reflect.Slice:
		return v.IsNil()
	default:
		return false
	}
}

// Post schedules a mutation on the window thread. A successful callback
// invalidates layout and paint; a callback error terminates the run.
// Post and Close may be called concurrently, including from a callback.
func (w *window) Post(fn func() error) error {
	if fn == nil {
		return w.mailbox.Post(nil)
	}
	return w.mailbox.Post(func() error {
		if err := w.runPostCallback(fn); err != nil {
			return err
		}
		w.invalidate()
		// A later callback in this wake can reopen the same editor. Stop
		// any stale native session before the mailbox runs that callback.
		return w.syncTextInput()
	})
}

// The Post epilogue may call element code, but only the submitted function
// may replace the root.
func (w *window) runPostCallback(fn func() error) error {
	w.postAllowsSetRoot = true
	defer func() { w.postAllowsSetRoot = false }()
	return fn()
}

// applyFocusRequest uses the current tree, after preceding work has finished.
func (w *window) applyFocusRequest(id ui.ID, blur bool) error {
	if err := w.reconcileInput(); err != nil {
		return err
	}
	if blur {
		if w.router.Focused() != "" {
			w.router.Blur()
			w.invalidate()
		}
	} else if _, registered := w.input.ids[id]; registered && w.router.Focus(id) == nil {
		// The router decides eligibility. Rejecting a target is a no-op, not
		// an application callback failure.
		w.invalidate()
	}
	// Reconciliation and focus setters can change text ownership even before
	// there is another frame. Complete the handoff within this mailbox slot.
	return w.syncTextInput()
}

// schedule is for code already on the window thread. Timed work is not a
// mailbox wake and only invalidates paint or layout if the callback asks.
func (w *window) schedule(key string, at time.Time, fn func(time.Time) error) bool {
	if fn == nil || !w.mailbox.Claim() {
		return false
	}
	return w.deadlines.Schedule(key, at, func(now time.Time) error {
		// Close can arrive between any two timed callbacks, including
		// while one is already running. A claim starts only this callback.
		if !w.mailbox.Claim() {
			return nil
		}
		if err := fn(now); err != nil {
			return fmt.Errorf("window: timed callback: %w", err)
		}
		// Close during the callback leaves native input cleanup to teardown.
		if !w.mailbox.Claim() {
			return nil
		}
		// The next callback or native event can arrive before another draw.
		return w.syncTextInput()
	})
}

// Close cancels unstarted callbacks and wakes the loop for a graceful exit.
// If waking fails, Close can be retried.
func (w *window) Close() error {
	if w.closeRequest != nil {
		return w.closeRequest()
	}
	if err := w.mailbox.Close(); err != nil {
		return err
	}
	if w.a11y != nil {
		w.a11y.stopActions()
	}
	return nil
}

// run runs once on the thread that owns the platform. It releases UI and
// native input state on exit, but platform teardown belongs to the caller.
func (w *window) run() (err error) {
	if w.ran {
		return errors.New("window: loop already run")
	}
	w.ran = true
	defer w.clearMotion()
	defer w.freezeImages()
	defer func() {
		w.cancelDrag()
		w.pointerDown = false
		defer w.mountOverlays(nil)
		w.router.Stop()
		err = errors.Join(err, w.setTextInput(ui.TextInputIntent{}), w.syncTextInputArea(nil))
	}()
	if w.a11y != nil {
		defer func() { err = errors.Join(err, w.a11y.close()) }()
	}
	defer w.mailbox.Stop()
	if w.a11y != nil {
		w.a11y.start()
		if w.a11y.transport != nil {
			if _, err := w.publishAccessibility(); err != nil {
				return err
			}
		}
	}

	if err := w.reconcileInput(); err != nil {
		return err
	}
	err = runloop.New(w.platform, w.routeNative).Run("window", runloop.Frame{
		OnQuit: w.nativeQuit,
		Dirty:  &w.dirty,
		Size:   w.frameSize,
		Draw: func(size ui.Size) (bool, error) {
			if !w.mailbox.Claim() {
				return false, errCloseRequested
			}
			return w.draw(size)
		},
		Deadlines: &w.deadlines,
	})
	if err == errCloseRequested {
		return nil
	}
	return err
}

func (w *window) invalidate() {
	w.images.paintOnly = false
	w.dirty, w.layoutDirty = true, true
	if w.a11y != nil {
		w.a11y.frameDirty = true
	}
}

func (w *window) routeNative(result sdl3.EventResult) error {
	if result == (sdl3.EventResult{}) {
		return nil
	}
	w.images.paintOnly = false
	if result.FullscreenChanged {
		w.fullscreen.Store(w.platform.Fullscreen())
	}
	var pending semantics.PendingAction
	if result.Wake {
		if w.a11y != nil && w.a11y.transport != nil {
			// A request arriving during this batch belongs to a later wake,
			// where callbacks posted during the batch still run first.
			pending = w.a11y.handoff.CapturePending()
		}
		// SDL has already removed this notification. Work posted during
		// Drain can now enqueue another wake for the next batch.
		quit, err := w.mailbox.Drain()
		if err != nil {
			return fmt.Errorf("window: service wake: %w", err)
		}
		if quit {
			return errCloseRequested
		}
	}
	if result.FocusLost || result.GeometryChanged && result.CancelPointer {
		// SDL marks hide and minimize as geometry changes that cancel the
		// pointer. A second event in the batch can show the window again
		// before the frame-size probe gets to see the hidden state.
		w.blink.Stop()
	}
	if result.FocusLost || result.CancelPointer {
		w.heldActivation = activationKeys{}
		w.heldContext = contextKeys{}
		if result.CancelPointer || !w.drags.nativeActive() || w.dragParticipant() != w.drags.active {
			w.cancelPointer()
		} else {
			// Keyboard focus can move between windows during compositor capture.
			w.resetPointer()
		}
	} else if result.MouseLeft && editor.ClearHover(&w.router) {
		w.invalidate()
	}
	if result.GeometryChanged {
		// A key can follow hide or restore before the next draw probes the size.
		if result.CancelPointer {
			w.frameHidden = true
			w.freezeImages()
		} else if w.frameHidden {
			if _, err := w.frameSize(); err != nil {
				return err
			}
		}
		w.invalidate()
		if w.a11y != nil {
			if err := w.dropAccessibilityFrame(); err != nil {
				return err
			}
		}
	}
	if result.Redraw {
		w.dirty = true
	}
	if result.Drag != nil {
		if err := w.routeDrag(*result.Drag); err != nil || !w.mailbox.Claim() {
			return err
		}
		return w.syncTextInput()
	}
	if result.SuppressKeyboard || (w.frameHidden && result.Event.Type == ui.EventKeyDown) {
		return nil
	}

	event := result.Event
	if (event.Type == ui.EventTextInput || event.Type == ui.EventTextEditing) && w.layerRevision() != w.layers.revision {
		// The old SDL session already supplied this event before a sibling
		// changed this window's layer. Do not send it to the new editor.
		return w.syncTextInput()
	}
	if w.modal() && w.layoutDirty && (event.Type == ui.EventKeyDown || event.Type == ui.EventTextInput || event.Type == ui.EventTextEditing) {
		if visible, err := w.layoutForInput(); !visible || err != nil {
			return err
		}
	}
	// A resize can hide an inline editor before the next dirty draw.
	// Do not let a queued text or commit event use its old bounds.
	if w.layoutDirty && (event.Type == ui.EventKeyDown || event.Type == ui.EventTextInput || event.Type == ui.EventTextEditing) {
		// A document edit can also precede line navigation in the same batch.
		if i, ok := w.input.ids[w.router.Focused()]; ok && (w.input.nodes[i].tableAccess != nil || w.input.nodes[i].multiline != nil && documentNavigation(event)) {
			layer := w.layerRevision()
			before := w.router.TextInput()
			if visible, err := w.layoutForInput(); !visible || err != nil {
				return err
			}
			if layer != w.layerRevision() || (before.Mode != ui.TextInputNone && w.router.TextInput().Mode == ui.TextInputNone) {
				return w.syncTextInput()
			}
		}
	}
	if event.Type == ui.EventKeyDown && (event.Key == "Tab" || event.Key == "LeftTab") {
		if err := w.reconcileInput(); err != nil {
			return err
		}
		// Overflow determines whether a viewport participates in traversal.
		if visible, err := w.layoutForInput(); !visible || err != nil {
			return err
		}
		// SDL gives ISO Left Tab its own key name on some layouts.
		if err := w.moveTabFocus(result.Shift || event.Key == "LeftTab"); err != nil {
			return err
		}
	} else if err := w.routeInput(event, result); err != nil {
		return err
	}
	// A handler may close the window. Teardown owns native input after close.
	if !w.mailbox.Claim() {
		return nil
	}
	if result.MouseEntered || result.MouseLeft || result.CancelPointer || result.FocusLost || event.Type == ui.EventPointerCancel || event.Type == ui.EventPointerDown || event.Type == ui.EventPointerMove || event.Type == ui.EventPointerUp || event.Type == ui.EventMouseWheel {
		w.syncCursor(result)
	}
	// SDL can change native focus without a logical input event. In case of
	// focus loss, route its preedit cancellation before stopping the session.
	if err := w.syncTextInput(); err != nil {
		return err
	}
	if pending != (semantics.PendingAction{}) {
		return w.drainAccessibility(pending)
	}
	return nil
}

func documentNavigation(event ui.Event) bool {
	if event.Type != ui.EventKeyDown {
		return false
	}
	switch event.Key {
	case "ArrowUp", "ArrowDown", "PageUp", "PageDown", "Home", "End":
		return true
	}
	return false
}

func (w *window) layoutForInput() (bool, error) {
	if !w.layoutDirty {
		return true, nil
	}
	size, err := w.frameSize()
	if err != nil || size == (ui.Size{}) {
		return false, err
	}
	if w.modal() {
		// Anchor placement needs the clipped origin from the current paint pass.
		// Never present a speculative frame or forward a gesture after anchor loss.
		before := w.layerRevision()
		_, _, _, err = w.prepareFrame(size, false)
		return err == nil && before == w.layerRevision(), err
	}
	return true, w.layout(size)
}

func (w *window) moveTabFocus(reverse bool) error {
	nodes := w.input.nodes
	focused := w.router.Focused()
	index, found := w.input.ids[focused]
	step := 1
	if reverse {
		step = -1
	}
	if !found && !reverse {
		// With no focus, forward starts at the first node and reverse wraps to the last.
		index = -1
	}
	for range nodes {
		index = (index + step + len(nodes)) % len(nodes)
		node := &nodes[index]
		if node.tabStop == nil || !w.targetEligible(node.id) || !node.tabStop.TabStop() {
			continue
		}
		if node.id != focused {
			if err := w.router.Focus(node.id); err != nil {
				return fmt.Errorf("window: move Tab focus: %w", err)
			}
			w.invalidate()
		}
		break
	}
	return nil
}

func (w *window) route(event ui.Event) error {
	return w.routeInput(event, sdl3.EventResult{})
}

func (w *window) routeInput(event ui.Event, result sdl3.EventResult) error {
	if event.Type == ui.EventNone || w.consumeNativeDragInput(event) {
		return nil
	}
	before := w.layers.revision
	if err := w.reconcileInput(); err != nil {
		return err
	}
	if (event.Type == ui.EventTextInput || event.Type == ui.EventTextEditing) && before != w.layerRevision() {
		return nil
	}
	// A late release from another device or button cannot consume a new press.
	if event.Type == ui.EventPointerUp && result.PointerButton != w.pointerButton {
		return nil
	}
	positional := false
	switch event.Type {
	case ui.EventPointerCancel:
		w.cancelPointer()
		return nil
	case ui.EventPointerMove, ui.EventPointerDown, ui.EventPointerUp, ui.EventMouseWheel:
		positional = true
		if visible, err := w.layoutForInput(); !visible || err != nil {
			return err
		}
	}

	if positional {
		viewport := ui.Rect{Width: w.viewport.Width, Height: w.viewport.Height}
		dragMotion := event.Type == ui.EventPointerMove && (w.pointerDown || w.gesture != nil)
		if !viewport.Contains(event.Pointer) && !dragMotion {
			if event.Type != ui.EventMouseWheel {
				w.cancelPointer()
			}
			return nil
		}
		if event.Target == "" {
			event.Target = w.root.ID()
		}
	}
	if w.dragInput(event, result) {
		return nil
	}
	if w.isContextPress(event, result) && !w.modal() {
		if _, _, _, err := w.prepareFrame(w.viewport, false); err != nil {
			return err
		}
	}
	if w.heldContext.consume(event, result.Repeat) {
		return nil
	}
	if w.layers.host != nil && !w.mailbox.Claim() {
		return nil
	}
	if event.Type == ui.EventPointerUp {
		// The standalone router accepts targeted releases without a press.
		// A native up must consume a down exactly once instead.
		if !w.pointerDown {
			return nil
		}
		w.pointerDown = false
	}
	if !w.targetEligible(event.Target) {
		if event.Type == ui.EventPointerDown || event.Type == ui.EventPointerUp {
			w.cancelPointer()
		}
		return nil
	}
	if event.Type == ui.EventMouseWheel {
		// If focus and wheel arrive in the same event batch, let the wheel
		// move from the revealed position rather than undoing it at paint.
		w.revealFocus()
	}
	layerRevision := w.layerRevision()
	focusRevision := editor.Revision(&w.router)
	focused := w.router.Focused()
	toFocus := event.Target == "" || event.Target == focused
	var shortcutFocus ui.ID
	if toFocus {
		shortcutFocus = focused
	}
	keyboard := nativeShortcut(result)
	if w.suppressShortcutRepeat(keyboard, event, shortcutFocus) {
		return nil
	}
	fallback := w.shortcutFallback(keyboard)
	hadPreedit := w.preeditOwner != ""
	var preeditOwner ui.ID
	if event.Type == ui.EventTextEditing && event.Text != "" {
		// Capture ownership before the editing handler can move focus.
		if intent := w.router.TextInput(); intent.Mode == ui.TextInputText {
			preeditOwner = intent.Owner
		}
	}
	keys := result.EditorModifiers()
	if event.Type == ui.EventKeyDown && keys.Ctrl && toFocus {
		keys = result.EditorKeys(w.platform, func() ui.TextInputIntent {
			if w.frameHidden || w.preeditOwner != "" || editor.Revision(&w.router) != focusRevision || !w.mailbox.Claim() {
				return ui.TextInputIntent{}
			}
			return w.router.TextInput()
		})
	}
	editor.SetKeys(&w.router, keys)
	press := w.contextPress(event, result)
	handled, err := w.router.Route(event)
	if press != nil {
		press.Open = nil
	}
	if err != nil {
		return fmt.Errorf("window: route event: %w", err)
	}
	if (handled || toFocus) && (event.Type == ui.EventTextEditing || event.Type == ui.EventTextInput) {
		// Native composition can be active even if the focused editor does
		// not render the preedit. A commit or empty edit ends it.
		w.preeditHandled = preeditOwner != "" && (handled || (w.preeditHandled && w.preeditOwner == preeditOwner))
		w.preeditOwner = preeditOwner
	} else if event.Type == ui.EventKeyDown && ime.Canceled(&w.router, string(w.preeditOwner)) {
		// Escape leaves the same document focused. Stop the old session so
		// SDL discards commits queued for the canceled composition.
		if i, ok := w.input.ids[w.preeditOwner]; ok && w.input.nodes[i].multiline != nil {
			if err := w.setTextInput(ui.TextInputIntent{}); err != nil {
				return err
			}
		}
		w.preeditOwner, w.preeditHandled = "", false
	}
	if event.Type == ui.EventPointerDown {
		w.pointerDown = handled
		w.pointerButton = result.PointerButton
		// Pointer focus targets an already visible hit. Revealing it again can
		// move the track after a down/up pair in one event batch.
		if revision := editor.Revision(&w.router); handled && revision != focusRevision {
			w.revealedFocus = revision
		}
		if !handled {
			w.router.Blur()
		}
	}
	w.invalidate()
	if w.layers.host != nil && !w.mailbox.Claim() {
		return nil
	}
	if err := w.reconcileInput(); err != nil {
		return err
	}
	// A focus transfer ends this press. Neither the old control nor its
	// replacement should activate a command for the same event.
	if layerRevision != w.layerRevision() {
		return nil
	}
	if !handled && editor.Revision(&w.router) == focusRevision {
		if toFocus && !hadPreedit && event.Type == ui.EventKeyDown {
			if opened, err := w.contextKey(event, result, fallback); opened || err != nil {
				return err
			}
		}
		if w.modal() && event.Type == ui.EventKeyDown && event.Key == "Escape" && !hadPreedit && !keys.Shift && !keys.Ctrl && !keys.Other && !result.Repeat && !result.SuppressKeyboard {
			w.dismissLayer()
			if !w.mailbox.Claim() {
				return nil
			}
			return w.reconcileInput()
		}
		if !hadPreedit && w.preeditOwner == "" && !result.SuppressKeyboard &&
			w.viewportKey(event, shortcutFocus, keys) {
			return w.reconcileInput()
		}
		if editor.Revision(&w.router) == focusRevision {
			return w.executeShortcut(fallback, shortcutFocus, event.Target)
		}
	}
	return nil
}

func (w *window) cancelPointer() {
	w.cancelDrag()
	w.resetPointer()
}

func (w *window) resetPointer() {
	w.pointerDown = false
	w.router.CancelPointer()
	w.invalidate()
}

func (w *window) reconcileInput() error {
	for range maxInputCleanupPasses {
		if w.layerRevision() != w.layers.revision {
			if err := w.changeLayer(); err != nil {
				return err
			}
			continue
		}
		w.input.refresh(&w.router)
		if g := w.dragParticipant(); g != nil && !g.eligibleIn(w) {
			w.cancelPointer()
			continue
		}
		changed, pointerCanceled := w.router.ReconcileInput(w.filter)
		if pointerCanceled {
			// An active drag already canceled the child press at the threshold.
			if w.gesture != nil && !w.gesture.started {
				w.cancelDrag()
			}
			w.pointerDown = false
		}
		if !changed {
			if w.layerRevision() != w.layers.revision {
				continue
			}
			if w.layers.pending {
				if err := w.focusLayer(); err != nil {
					return err
				}
				continue
			}
			return nil
		}
		w.invalidate()
		// Each step can run element code. Refresh before deciding whether
		// the next interaction still needs to be cleared.
	}
	return fmt.Errorf("window: input eligibility did not settle after %d cleanup passes", maxInputCleanupPasses)
}

func (w *window) targetEligible(id ui.ID) bool {
	index, exists := w.input.ids[id]
	return !exists || (w.input.nodes[index].eligible && (w.eligible == nil || w.eligible(id)))
}

func (w *window) frameSize() (ui.Size, error) {
	size, err := w.platform.FrameSize()
	if err != nil {
		return ui.Size{}, fmt.Errorf("window: frame size: %w", err)
	}
	w.frameHidden = size.Width <= 0 || size.Height <= 0
	if w.frameHidden {
		size = ui.Size{}
		w.freezeImages()
		w.blink.Stop()
		w.cancelPointer()
	}
	if a := w.a11y; a != nil {
		viewport := a.frame.viewport
		if viewport != (ui.Rect{}) && size != (ui.Size{Width: viewport.Width, Height: viewport.Height}) {
			w.invalidate()
			if err := w.dropAccessibilityFrame(); err != nil {
				return ui.Size{}, err
			}
		}
	}
	return size, nil
}

func (w *window) layout(size ui.Size) error {
	if !w.layoutDirty && w.viewport == size {
		return nil
	}
	w.motion.begin()
	if err := sdl3.WithLayoutText(w.platform, func(measure ui.TextMeasurer, shape ui.TextShaper) error {
		ctx := &ui.LayoutContext{Measure: measure, Shape: shape}
		motion.Bind(ctx, &w.motion.frame)
		_, err := w.root.Layout(ctx, ui.Constraints{Min: size, Max: size})
		return err
	}); err != nil {
		return fmt.Errorf("window: layout: %w", err)
	}
	w.motion.pending = true
	w.viewport, w.layoutDirty = size, false
	return w.reconcileInput()
}

func (w *window) draw(size ui.Size) (bool, error) {
	a := w.a11y
	collectBounds := a != nil && a.transport != nil
	// A timer is paint-only only if no input, layout or accessibility work
	// has since made the frame dirty for another reason.
	imageOnly := w.images.paintOnly && !w.textAreaDirty && !w.layoutDirty && size != (ui.Size{}) && size == w.viewport &&
		w.layerRevision() == w.layers.revision && !w.layers.pending &&
		(!collectBounds || !a.frameDirty && a.actionRetry == (semantics.PendingAction{}))
	var frame *ui.PaintContext
	var owner string
	var revision uint64
	if size != (ui.Size{}) {
		// Reuse pending layout until established motion is due for a sample.
		// New activations anchor on commit, not on the layout clock.
		if at := w.motion.frame.AbsoluteDeadline(); w.motion.pending && !at.IsZero() && !w.motion.time().Before(at) {
			w.invalidate()
		}
		var ctx *ui.PaintContext
		var err error
		ctx, owner, revision, err = w.prepareFrame(size, collectBounds)
		if err != nil || ctx == nil {
			return false, err
		}
		// Paint can retire a misplaced overlay and invalidate real input.
		imageOnly = imageOnly && w.images.paintOnly && !w.textAreaDirty
		sampledAt := w.motion.time()
		commands := w.sampleImages(ctx.Commands(), size, sampledAt)
		result, err := w.platform.DrawFrame(w.background, commands, false)
		if result.Presented && err == nil {
			w.presentImages(sampledAt)
		}
		clear(w.images.sampled)
		if err != nil {
			return false, fmt.Errorf("window: draw frame: %w", err)
		}
		if result.Presented {
			w.commitMotion()
			w.images.paintOnly = false
			frame = ctx
			if !imageOnly && w.mailbox.Claim() {
				w.syncCursor(sdl3.EventResult{})
			}
		}
	} else {
		w.freezeImages()
	}
	if !imageOnly {
		if err := w.syncTextInput(); err != nil {
			return false, err
		}
		if err := w.syncTextInputArea(frame); err != nil {
			return false, err
		}
	}
	// Keep the phase through a presentation retry without arming another
	// half-cycle. A successful frame must contain the editor after clipping.
	if frame != nil && owner != "" && ui.ID(owner) == w.caretOwner && !w.layoutDirty {
		_, visible := frame.TextInputArea(w.caretOwner)
		w.blink.Sync(&w.deadlines, &w.dirty, owner, revision, visible, w.motion.time())
	} else if frame != nil || size == (ui.Size{}) {
		w.blink.Stop()
	}
	if collectBounds && !imageOnly {
		// Input cleanup during layout or after painting can invalidate the
		// frame. In that case, as with a skipped draw, expose no action bounds.
		if w.layoutDirty {
			a.frame = accessibilityFrame{}
		} else {
			a.frame = w.input.captureAccessibilityFrame(frame, size)
		}
		a.frameDirty = false
		if _, err := w.publishAccessibility(); err != nil {
			return false, err
		}
		a.handoff.WakePending(a.actionRetry)
		a.actionRetry = semantics.PendingAction{}
	}
	return frame != nil, nil
}

func (w *window) paintRoot(ctx *ui.PaintContext) (owner string, revision uint64) {
	if w.keyboardFocused() {
		if target := w.editableOwner(w.router.TextInput()); target != "" {
			caret.Begin(ctx, string(target), &w.blink)
			defer func() { owner, revision = caret.End(ctx) }()
		}
	}
	w.root.Paint(ctx)
	return
}

func (w *window) syncTextInput() error {
	w.images.paintOnly = false
	if err := w.reconcileInput(); err != nil {
		return err
	}
	if w.frameHidden {
		if w.preeditOwner != "" && w.preeditHandled {
			if intent := w.router.TextInput(); intent.Mode == ui.TextInputText && intent.Owner == w.preeditOwner {
				// Once native input stops, SDL cannot cancel this preedit on
				// focus loss. Send cancellation to logical focus, not to the
				// native owner, which may be shared by multiple focus targets.
				if err := w.route(ui.Event{Type: ui.EventTextEditing, EditStart: -1, EditLength: -1}); err != nil {
					return err
				}
			}
		}
		return w.setTextInput(ui.TextInputIntent{})
	}
	intent := w.router.TextInput()
	var draft uint64
	if i, ok := w.input.ids[intent.Owner]; ok {
		node := w.input.nodes[i]
		draft = tablesem.Draft(node.tableAccess)
		if editor.CancelStale(node.multiline) {
			if err := w.setTextInput(ui.TextInputIntent{}); err != nil {
				return err
			}
			w.invalidate()
		}
	}
	// Consecutive drafts share one focus ID. Stop the old session so
	// SDL discards its pending edit and commit events.
	if draft != 0 && w.tableDraft != 0 && draft != w.tableDraft {
		if err := w.setTextInput(ui.TextInputIntent{}); err != nil {
			return err
		}
	}
	w.tableDraft = draft
	return w.setTextInput(intent)
}

func (w *window) keyboardFocused() bool {
	p, ok := w.platform.(interface{ KeyboardFocused() bool })
	return ok && p.KeyboardFocused()
}

func (w *window) editableOwner(intent ui.TextInputIntent) ui.ID {
	if !w.frameHidden && (intent.Mode == ui.TextInputText || intent.Mode == ui.TextInputPassword) {
		return intent.Owner
	}
	return ""
}

func (w *window) setTextInput(intent ui.TextInputIntent) error {
	owner := w.editableOwner(intent)
	if owner != "" && !w.keyboardFocused() {
		owner = ""
	}
	mode := intent.Mode
	if owner == "" {
		mode = ui.TextInputNone
	}
	if owner != w.caretOwner || mode != w.textInputMode {
		// SDL clears the area on a session change. A later image tick in
		// the same timer batch must not bypass the area update.
		w.textAreaDirty = true
		w.textInputMode = mode
	}
	if owner != w.caretOwner {
		w.blink.Stop()
		w.caretOwner = owner
	}
	if intent.Mode != ui.TextInputText || intent.Owner != w.preeditOwner {
		w.preeditOwner, w.preeditHandled = "", false
	}
	if err := w.platform.SetTextInput(intent); err != nil {
		return fmt.Errorf("window: sync text input: %w", err)
	}
	return nil
}

func (w *window) syncTextInputArea(frame *ui.PaintContext) error {
	if err := w.platform.SyncTextInputArea(frame); err != nil {
		return fmt.Errorf("window: sync text input area: %w", err)
	}
	if frame != nil || w.caretOwner == "" {
		w.textAreaDirty = false
	}
	return nil
}
