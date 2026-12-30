package window

import (
	"fmt"
	"os"
	"sync/atomic"

	"github.com/metalgrid/weld/internal/semantics"
	"github.com/metalgrid/weld/ui"
)

type accessibilityOptions struct {
	name, title string
	open        func(string, accessibilityDispatch) (accessibilityTransport, error)
}

// Only the handoff and stopped flag are shared with concurrent producers.
// The window thread owns the transport and the last presented geometry.
type windowAccessibility struct {
	options    accessibilityOptions
	handoff    *semantics.ActionHandoff
	stopped    atomic.Bool
	transport  accessibilityTransport
	frame      accessibilityFrame
	generation uint64

	// Hit testing can relayout before repainting. Keep invalidation separate
	// from layoutDirty so that only presentation can refresh action geometry.
	frameDirty  bool
	actionRetry semantics.PendingAction
}

func (a *windowAccessibility) start() {
	if a.stopped.Load() {
		return
	}
	transport, err := a.options.open(a.options.name, a.handoff.Request)
	if err != nil {
		a.stopActions()
		fmt.Fprintf(os.Stderr, "weld: accessibility unavailable: %v\n", err)
		return
	}
	a.transport = transport
}

func (a *windowAccessibility) stopActions() {
	a.stopped.Store(true)
	a.handoff.Close()
}

func (a *windowAccessibility) close() error {
	a.stopActions()
	if a.transport != nil {
		if err := a.transport.Close(); err != nil {
			return fmt.Errorf("window: close accessibility transport: %w", err)
		}
	}
	return nil
}

func (w *window) publishAccessibility() (semantics.Snapshot, error) {
	a := w.a11y
	snapshot, err := w.input.accessibilitySnapshot(&w.router, a.options.title, a.frame)
	// An invalid snapshot clears the old publication rather than leaving
	// outdated permissions visible to the transport until teardown.
	a.transport.Publish(snapshot.WithTreeGeneration(a.generation))
	return snapshot, err
}

// retireTreeAccessibility runs on the window thread immediately after a new
// root is committed. It keeps the transport, invalidates the old tree's
// identities, and withholds action geometry until the new tree is presented.
func (w *window) retireTreeAccessibility() error {
	a := w.a11y
	if a == nil {
		return nil
	}
	a.frame = accessibilityFrame{}
	a.frameDirty = true
	a.actionRetry = semantics.PendingAction{}
	generation, err := a.handoff.RetireTree()
	if err != nil {
		a.stopActions()
		if a.transport != nil {
			a.transport.Publish(semantics.Snapshot{})
		}
		return fmt.Errorf("window: retire accessibility tree: %w", err)
	}
	a.generation = generation
	if a.transport == nil {
		return nil
	}
	_, err = w.publishAccessibility()
	return err
}

func (w *window) dropAccessibilityFrame() error {
	if a := w.a11y; a.frame.viewport != (ui.Rect{}) {
		a.frame = accessibilityFrame{}
		_, err := w.publishAccessibility()
		return err
	}
	return nil
}

func (w *window) refreshAccessibility() (semantics.Snapshot, error) {
	if w.a11y.frame.viewport != (ui.Rect{}) {
		// SDL may already report a new drawable before delivering its event.
		if _, err := w.frameSize(); err != nil {
			return semantics.Snapshot{}, err
		}
	}
	if err := w.syncTextInput(); err != nil {
		return semantics.Snapshot{}, err
	}
	return w.publishAccessibility()
}

func (w *window) drainAccessibility(pending semantics.PendingAction) error {
	a := w.a11y
	if a.frameDirty && a.frame.viewport != (ui.Rect{}) {
		// Let the bounded event batch finish before repainting, then use a new
		// wake so callbacks still get priority over the deferred action.
		a.actionRetry = pending
		return nil
	}
	var current semantics.Snapshot
	var actionErr error
	// Keep the window-side error even if the request times out while the
	// snapshot is being built. Such an error still ends the window loop.
	_ = a.handoff.DrainPending(pending, func() (semantics.Snapshot, error) {
		current, actionErr = w.refreshAccessibility()
		if a.frameDirty {
			// Reconciliation itself can invalidate geometry.
			return semantics.Snapshot{}, actionErr
		}
		return current, actionErr
	}, func(id ui.ID, action semantics.Action) bool {
		node, _ := current.Node(id) // The handoff checked this fresh node's permission.
		var handled bool
		handled, actionErr = w.applyAccessibilityAction(node, action)
		return handled && actionErr == nil
	})
	return actionErr
}

func (w *window) applyAccessibilityAction(node semantics.Node, action semantics.Action) (bool, error) {
	if w.layerRevision() != w.layers.revision || !w.targetEligible(node.ID) || w.router.Disabled(node.ID) || w.a11y.stopped.Load() {
		return false, nil
	}
	var handled bool
	var err error
	switch action {
	case semantics.ActionFocus:
		err = w.router.Focus(node.ID)
		handled = err == nil
	case semantics.ActionActivate:
		var key ui.Key
		switch node.Role {
		case semantics.RoleButton:
			key = "Enter"
		case semantics.RoleCheckbox, semantics.RoleSwitch:
			key = "Space"
		default:
			return false, nil
		}
		handled, err = w.router.Route(ui.Event{Type: ui.EventKeyDown, Target: node.ID, Key: key})
	default:
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("window: route accessibility action: %w", err)
	}
	if !w.mailbox.Claim() {
		return handled, nil
	}
	// A handler may mutate even if it returns false. Reconcile native input
	// and publish the resulting live state before releasing the waiter. The
	// last presented bounds are not a basis for another action until repaint.
	w.invalidate()
	_, err = w.refreshAccessibility()
	return handled, err
}
