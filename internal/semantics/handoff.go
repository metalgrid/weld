package semantics

import (
	"context"
	"errors"
	"math"
	"strings"
	"sync"
	"time"

	"github.com/metalgrid/weld/ui"
)

// ActionHandoff hands at most one action to a UI event loop. It does not own
// a goroutine, a snapshot, or any live UI state.
type ActionHandoff struct {
	mu         sync.Mutex
	wake       func() error
	pending    *actionRequest
	closed     bool
	generation uint64
}

type actionRequest struct {
	ctx        context.Context
	id         ui.ID
	action     Action
	generation uint64
	started    bool // Protected by ActionHandoff.mu.
	result     chan bool
}

// NewActionHandoff takes a thread-safe wake function such as Platform.Wake.
// Wake must return promptly and must not call Drain or reenter the handoff.
func NewActionHandoff(wake func() error) *ActionHandoff {
	return &ActionHandoff{wake: wake}
}

// Request takes a published ID from callers outside the UI thread. It returns false
// if the request cannot be queued, is canceled before dispatch, or is refused
// by the UI. Once dispatch starts, it returns the actual result even if the
// caller cancels: a synchronous widget callback cannot be rolled back.
func (h *ActionHandoff) Request(ctx context.Context, id ui.ID, action Action) bool {
	generation, local, ok := splitTreeID(id)
	if !ok || (action != ActionFocus && action != ActionActivate) {
		return false
	}
	h.mu.Lock()
	if h.closed || h.generation != generation || h.pending != nil || h.wake == nil || !actionContextActive(ctx) {
		h.mu.Unlock()
		return false
	}
	r := &actionRequest{
		ctx: ctx, id: ui.ID(strings.Clone(string(local))), action: action,
		generation: generation, result: make(chan bool, 1),
	}
	h.pending = r
	// Do not let an earlier or coalesced wake dispatch this request until
	// we know that its own wake succeeded.
	if h.wake() != nil {
		h.pending = nil
		h.mu.Unlock()
		return false
	}
	h.mu.Unlock()

	select {
	case handled := <-r.result:
		return handled
	case <-ctx.Done():
		h.mu.Lock()
		if h.pending == r && !r.started {
			h.pending = nil
		}
		started := r.started
		h.mu.Unlock()
		if started {
			return <-r.result
		}
		return false
	}
}

// PendingAction identifies the request observed at wake entry. Its zero value
// identifies no request. Capturing it does not start the action.
type PendingAction struct{ request *actionRequest }

// CapturePending records which request may be serviced after other wake work.
func (h *ActionHandoff) CapturePending() PendingAction {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.pending == nil || h.pending.started {
		return PendingAction{}
	}
	return PendingAction{request: h.pending}
}

// WakePending requests another wake for a captured request whose first wake
// could not service it. If waking fails, only that request is refused.
func (h *ActionHandoff) WakePending(pending PendingAction) {
	r := pending.request
	if r == nil {
		return
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.pending == r && !r.started && h.wake() != nil {
		h.pending = nil
		r.result <- false
	}
}

// Drain services a wake on the UI thread. Current must produce a fresh
// snapshot from UI state. Dispatch must check the current live router or
// action binding before applying the action and return whether it handled it.
// Both functions run synchronously on the calling thread, outside the lock.
// If either panics, Drain releases the waiter with false and lets the panic
// continue on that thread.
func (h *ActionHandoff) Drain(current func() (Snapshot, error), dispatch func(ui.ID, Action) bool) error {
	return h.DrainPending(h.CapturePending(), current, dispatch)
}

// DrainPending behaves like Drain, but only services the captured request.
// A request that arrived later or replaced a canceled one needs its own wake.
func (h *ActionHandoff) DrainPending(pending PendingAction, current func() (Snapshot, error), dispatch func(ui.ID, Action) bool) error {
	r := pending.request
	if r == nil {
		return nil
	}
	h.mu.Lock()
	if h.pending != r || r.started {
		h.mu.Unlock()
		return nil
	}
	h.mu.Unlock()

	// Keep the result false until dispatch returns. Cleanup also runs on a
	// panic, without recovering it or touching a replacement request.
	handled := false
	defer func() {
		h.mu.Lock()
		if h.pending == r {
			h.pending = nil
			r.result <- handled
		}
		h.mu.Unlock()
	}()

	snapshot, err := current()
	node, found := snapshot.Node(r.id)

	h.mu.Lock()
	if h.pending != r {
		h.mu.Unlock()
		return nil // Cancellation or shutdown retired this request.
	}
	if h.generation != r.generation || !actionContextActive(r.ctx) || err != nil || !found || node.Disabled || !node.Allows(r.action) {
		h.mu.Unlock()
		return err
	}
	// This is the dispatch boundary: cancellation can no longer abandon
	// the result, and the slot stays busy until the callback returns.
	r.started = true
	h.mu.Unlock()

	handled = dispatch(r.id, r.action)
	return nil
}

// RetireTree invalidates actions for the former tree, including any
// captured request not yet dispatched. It returns the new generation to
// publish. The UI thread calls it when committing a root replacement.
func (h *ActionHandoff) RetireTree() (uint64, error) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.refusePending()
	if h.generation == math.MaxUint64 {
		h.closed = true
		return 0, errors.New("semantics: accessibility tree generation exhausted")
	}
	h.generation++
	return h.generation, nil
}

// Close refuses new work and releases a caller waiting on an undispatched
// request. It does not interrupt an action that has started dispatching.
func (h *ActionHandoff) Close() {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.closed = true
	h.refusePending()
}

func (h *ActionHandoff) refusePending() {
	if r := h.pending; r != nil && !r.started {
		h.pending = nil
		r.result <- false
	}
}

func actionContextActive(ctx context.Context) bool {
	deadline, hasDeadline := ctx.Deadline()
	return ctx.Err() == nil && (!hasDeadline || time.Now().Before(deadline))
}
