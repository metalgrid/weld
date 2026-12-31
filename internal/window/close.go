package window

import (
	"errors"
	"sync"

	"github.com/metalgrid/weld/internal/mailbox"
)

type CloseDecision uint8

const (
	CloseAccept CloseDecision = iota
	CloseVeto
	CloseDefer
)

type CloseSource uint8

const (
	CloseNative CloseSource = iota
	CloseExplicit
	CloseQuit
)

var ErrCloseRequestExpired = errors.New("window: close request expired")

// A retained reply must not keep the retired window or session alive.
type CloseRequest struct {
	Source CloseSource
	owner  *Handle
}

type closeState struct {
	owner   *Handle
	handler func(*CloseRequest) CloseDecision
	entry   *applicationWindow
	vote    CloseDecision // UI thread only

	// Producers never call user code or acquire the application lock here.
	mu          sync.Mutex
	pending     *CloseRequest
	answered    bool
	accept      bool
	startQueued bool
}

// OnCloseRequest installs the handler during build on the UI thread.
func (h *Handle) OnCloseRequest(fn func(*CloseRequest) CloseDecision) {
	c := &h.core.Load().guard
	c.owner, c.handler = h, fn
}

func (h *Handle) RequestClose() error {
	w := h.core.Load()
	if w == nil {
		return mailbox.ErrClosed
	}
	c := &w.guard
	c.mu.Lock()
	defer c.mu.Unlock()
	if !w.mailbox.Claim() {
		return mailbox.ErrClosed
	}
	if c.pending != nil || c.startQueued {
		return nil
	}
	if err := w.mailbox.PostClose(w.startClose); err != nil {
		return err
	}
	c.startQueued = true
	return nil
}

func (r *CloseRequest) Resolve(accept bool) error {
	w := r.owner.core.Load()
	if w == nil {
		return ErrCloseRequestExpired
	}
	c := &w.guard
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.pending != r || c.answered || !w.mailbox.Claim() {
		return ErrCloseRequestExpired
	}
	if err := w.mailbox.PostClose(w.applyReply); err != nil {
		if errors.Is(err, mailbox.ErrClosed) {
			return ErrCloseRequestExpired
		}
		return err
	}
	c.answered, c.accept = true, accept
	return nil
}

func (w *window) startClose() error { return w.askClose(CloseExplicit) }

func (w *window) askClose(source CloseSource) error {
	c := &w.guard
	c.mu.Lock()
	if source != CloseExplicit && c.startQueued {
		w.mailbox.CancelClose()
	}
	c.startQueued = false
	if c.pending != nil || !w.mailbox.Claim() {
		c.mu.Unlock()
		return nil
	}
	r := &CloseRequest{Source: source, owner: c.owner}
	c.pending = r
	c.vote = CloseDefer
	c.answered = false
	c.mu.Unlock()

	decision := CloseAccept
	if c.handler != nil {
		decision = c.handler(r)
		w.invalidate()
	}
	if !w.mailbox.Claim() {
		return nil
	}
	if decision != CloseDefer {
		if decision != CloseAccept && decision != CloseVeto {
			return errors.New("window: invalid close decision")
		}
		// Ignore even a reply that raced the return from an immediate handler.
		c.mu.Lock()
		c.answered = true
		w.mailbox.CancelClose()
		c.mu.Unlock()
		w.finishClose(decision)
	}
	if c.handler != nil && w.mailbox.Claim() {
		return w.syncTextInput()
	}
	return nil
}

func (w *window) applyReply() error {
	c := &w.guard
	c.mu.Lock()
	accept := c.accept
	c.mu.Unlock()
	if accept {
		w.finishClose(CloseAccept)
	} else {
		w.finishClose(CloseVeto)
	}
	// Commit the last vote before the next callback in this same batch.
	if c.entry != nil {
		a := c.entry.app
		a.mu.Lock()
		a.settleQuit()
		a.mu.Unlock()
	}
	return nil
}

func (w *window) resetClose() {
	c := &w.guard
	c.mu.Lock()
	w.mailbox.CancelClose()
	c.pending = nil
	c.answered = false
	c.mu.Unlock()
}

func (w *window) finishClose(decision CloseDecision) {
	c := &w.guard
	if c.entry != nil && c.entry.app.voting {
		c.vote = decision
		c.mu.Lock()
		c.answered = true
		c.mu.Unlock()
		return
	}
	if decision == CloseVeto {
		w.resetClose()
		return
	}
	if c.entry == nil {
		w.mailbox.Stop()
		return
	}
	entry := c.entry
	a := entry.app
	a.mu.Lock()
	defer a.mu.Unlock()
	if !entry.closing {
		a.enqueueCloseLocked(entry)
		w.mailbox.Stop()
		if a.primary == entry {
			a.stopLocked()
		}
	}
}

func (w *window) nativeQuit(global bool) error {
	source := CloseNative
	if global {
		source = CloseQuit
	}
	if err := w.askClose(source); err != nil {
		return err
	}
	if !w.mailbox.Claim() {
		return errCloseRequested
	}
	return nil
}

// nativeQuit holds the live set fixed for the vote. An unconditional Close
// can still retire a member. No user handler runs under the lifecycle lock.
func (a *application) nativeQuit() error {
	return a.turn(func() error {
		if a.voting {
			return nil
		}
		a.voting = true
		for _, entry := range a.live {
			entry.core.guard.vote = CloseDefer
			if err := entry.core.askClose(CloseQuit); err != nil {
				return err
			}
		}
		return nil
	})
}

// settleQuit runs on the UI thread under a.mu before detaching windows.
// An explicit close during a deferral removes that window from the vote.
func (a *application) settleQuit() {
	if !a.voting || a.state != applicationActive {
		return
	}
	waiting := false
	for _, entry := range a.live {
		switch entry.core.guard.vote {
		case CloseVeto:
			for _, member := range a.live {
				member.core.resetClose()
			}
			a.voting = false
			return
		case CloseDefer:
			waiting = waiting || !entry.closing
		}
	}
	if !waiting {
		a.stopLocked()
	}
}
