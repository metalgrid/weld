package window

import (
	"context"
	"errors"
	"fmt"
	"math"
	"os"
	"slices"
	"strings"
	"sync/atomic"

	"github.com/metalgrid/weld/internal/semantics"
	"github.com/metalgrid/weld/ui"
)

// The UI thread owns application accessibility except for the immutable
// publication read by the transport's action producers.
type applicationAccessibility struct {
	name      string
	open      func(string, accessibilityDispatch) (accessibilityTransport, error)
	transport accessibilityTransport
	nextScope uint64
	windows   []*applicationAccessibilityWindow
	current   atomic.Pointer[applicationAccessibilityPublication]
}

type applicationAccessibilityPublication struct {
	tree     semantics.Snapshot
	handoffs map[uint64]*semantics.ActionHandoff
}

// One window's publisher contributes a local tree, but never owns or closes
// the shared transport. It is installed only for a committed, opted-in window.
type applicationAccessibilityWindow struct {
	owner   *applicationAccessibility
	handle  *Handle
	local   semantics.WindowSnapshot
	handoff *semantics.ActionHandoff
}

func (a *applicationAccessibility) checkName(name string) error {
	if name == "" {
		return nil
	}
	if err := ValidateAccessibilityName(name); err != nil {
		return fmt.Errorf("window: %w", err)
	}
	if a.name != "" && a.name != name {
		return errors.New("window: accessibility application name conflicts with the committed name")
	}
	if len(a.windows) == semantics.MaxWindows || a.nextScope == math.MaxUint64 {
		return errors.New("window: application accessibility window limit reached")
	}
	return nil
}

func (a *applicationAccessibility) commit(entry *applicationWindow, initial semantics.Snapshot) {
	w := entry.core.a11y
	if w == nil {
		return
	}
	if a.name == "" {
		// Reserve the name independently of transport availability. Do not
		// reconnect on subsequent windows or when the last opt-in closes.
		a.name = w.options.name
		open := a.open
		if open == nil {
			open = openAccessibilityTransport
		}
		transport, err := open(a.name, a.request)
		if err != nil {
			fmt.Fprintf(os.Stderr, "weld: accessibility unavailable: %v\n", err)
		} else {
			a.transport = transport
		}
	}
	if a.transport == nil || w.stopped.Load() {
		w.stopActions()
		return
	}
	a.nextScope++
	pub := &applicationAccessibilityWindow{
		owner: a, handle: entry.handle, handoff: w.handoff,
		local: semantics.WindowSnapshot{Scope: a.nextScope, Tree: initial},
	}
	a.windows = append(a.windows, pub)
	w.transport = pub
	a.publish()
}

func (a *applicationAccessibility) publish() {
	windows := make([]semantics.WindowSnapshot, 0, len(a.windows))
	handoffs := make(map[uint64]*semantics.ActionHandoff, len(a.windows))
	for _, w := range a.windows {
		windows = append(windows, w.local)
		handoffs[w.local.Scope] = w.handoff
	}
	tree, err := semantics.NewApplicationSnapshot(windows)
	if err != nil {
		// Retire both the visible tree and its ingress if composition fails.
		a.current.Store(nil)
		fmt.Fprintf(os.Stderr, "weld: accessibility publication failed: %v\n", err)
	} else {
		a.current.Store(&applicationAccessibilityPublication{tree: tree, handoffs: handoffs})
	}
	a.transport.Publish(tree)
}

func (a *applicationAccessibility) request(ctx context.Context, id ui.ID, action semantics.Action) bool {
	current := a.current.Load()
	if current == nil {
		return false
	}
	scope, published, ok := semantics.SplitScopedID(id)
	if !ok {
		return false
	}
	if node, ok := current.tree.Node(id); !ok || node.Disabled || !node.Allows(action) {
		return false
	}
	// Keep the tree generation attached through handoff admission. A producer
	// may still hold this publication when the root or window is retired.
	return current.handoffs[scope].Request(ctx, published, action)
}

func (a *applicationAccessibility) close() {
	a.current.Store(nil)
	a.windows = nil
	if transport := a.transport; transport != nil {
		a.transport = nil
		transport.Publish(semantics.Snapshot{})
		// No producer can reach native state now. Registry I/O belongs to
		// the detached transport and must not delay native session teardown.
		go func() {
			if err := transport.Close(); err != nil {
				fmt.Fprintf(os.Stderr, "weld: close application accessibility transport: %v\n", err)
			}
		}()
	}
}

func (w *applicationAccessibilityWindow) Publish(snapshot semantics.Snapshot) {
	w.local.Tree = snapshot
	w.owner.publish()
}

// Close does not own transport shutdown or subtree retirement. The application
// retires the whole detached batch before disposing any of its windows.
func (w *applicationAccessibilityWindow) Close() error { return nil }

func (a *applicationAccessibility) retireDetached() {
	previous := len(a.windows)
	a.windows = slices.DeleteFunc(a.windows, func(w *applicationAccessibilityWindow) bool {
		return w.handle.core.Load() == nil
	})
	if len(a.windows) != previous {
		a.publish()
	}
}

func (entry *applicationWindow) prepareAccessibility(options applicationWindowOptions) {
	if options.accessibilityName != "" {
		entry.core.a11y = &windowAccessibility{
			options: accessibilityOptions{name: strings.Clone(options.accessibilityName)},
			handoff: semantics.NewActionHandoff(entry.wakeAccessibility),
		}
	}
}

func (entry *applicationWindow) wakeAccessibility() error {
	shared := entry.app.sharedWake
	if shared == nil {
		return entry.app.wake()
	}
	shared.mu.Lock()
	defer shared.mu.Unlock()
	if err := shared.notifyLocked(); err != nil {
		return err
	}
	// The handoff still holds its own lock, so the request cannot be
	// captured before its generation has been published.
	entry.actionGeneration.Store(shared.served + 1)
	return nil
}

func (entry *applicationWindow) captureAccessibility(generation uint64) {
	a := entry.core.a11y
	if a == nil || a.transport == nil {
		return
	}
	pending := a.handoff.CapturePending()
	// Do not hold the shared wake lock while capturing: producers acquire
	// the handoff lock first. Read the generation after the identity so a
	// request admitted just after consume cannot borrow the older wake.
	if entry.actionGeneration.Load() > generation {
		pending = semantics.PendingAction{}
	}
	entry.pendingAction = pending
}

func (entry *applicationWindow) readyAccessibility() bool {
	pending := entry.pendingAction
	if pending == (semantics.PendingAction{}) {
		return false
	}
	a := entry.core.a11y
	// Retire a stale capture even if callbacks or repaint would defer a
	// live action. Cancellation need not generate another wake.
	if pending != a.handoff.CapturePending() {
		entry.pendingAction = semantics.PendingAction{}
		return false
	}
	return !entry.queue.hasPending() && !a.waitingForFrame()
}

func (entry *applicationWindow) dispatchAccessibility() error {
	return entry.app.dispatchWindow(entry.handle, func(w *window) error {
		// A producer may post while the UI thread enters the turn. Leave the
		// captured action for later if that callback was admitted first.
		if entry.queue.hasPending() {
			return nil
		}
		pending := entry.pendingAction
		entry.pendingAction = semantics.PendingAction{}
		return w.drainAccessibility(pending)
	})
}

func (entry *applicationWindow) initialAccessibility(title string) (semantics.Snapshot, error) {
	w := entry.core
	if a := w.a11y; a != nil {
		snapshot, err := w.input.accessibilitySnapshot(&w.router, title, a.frame)
		if err != nil {
			return semantics.Snapshot{}, err
		}
		// The snapshot validated and cloned the title. Keep its bounded copy
		// for later frames rather than retaining the caller's backing string.
		root, _ := snapshot.Node(snapshot.Root())
		a.options.title = root.Label
		return snapshot.WithTreeGeneration(a.generation), nil
	}
	return semantics.Snapshot{}, nil
}

func (entry *applicationWindow) stopAccessibility() {
	if a := entry.core.a11y; a != nil {
		a.stopActions()
	}
}

// serviceApplicationCallbacks drains one scheduler batch without also taking
// an accessibility action. The scheduler must exhaust the target's queued
// callbacks before servicing an action, even across several bounded batches.
func (w *window) serviceApplicationCallbacks() error {
	quit, err := w.mailbox.Drain()
	if err != nil {
		return fmt.Errorf("window: service wake: %w", err)
	}
	if quit {
		return errCloseRequested
	}
	return w.syncTextInput()
}

func (a *windowAccessibility) waitingForFrame() bool {
	return a.frameDirty && a.frame.viewport != (ui.Rect{})
}

// applicationAccessibilityPending reports work independently of the mailbox.
// A request waiting for repaint must not keep the dispatcher spinning during
// a frame retry. Recheck after draw, even if no native event arrived.
func (w *window) applicationAccessibilityPending() semantics.PendingAction {
	a := w.a11y
	if a == nil || a.transport == nil || a.waitingForFrame() {
		return semantics.PendingAction{}
	}
	return a.handoff.CapturePending()
}
