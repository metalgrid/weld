package window

import (
	"fmt"
	"sync"

	"github.com/metalgrid/weld/internal/mailbox"
)

const (
	applicationMailboxCapacity    = 256
	applicationCompletionCapacity = 1
	applicationCloseCapacity      = 2
	applicationCallbackBatch      = 16
)

// applicationWake publishes one native notification for a group of callbacks
// and accessibility actions. A notification must be consumed before its work
// may run. Reentrant posts use a later wake generation.
// The mutex protects both generations and every mailbox in this group; it is
// never held while calling an application callback or acquiring app.mu.
type applicationWake struct {
	mu      sync.Mutex
	signal  func() error
	pending bool
	served  uint64
}

func (w *applicationWake) notify() error {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.notifyLocked()
}

func (w *applicationWake) notifyLocked() error {
	if !w.pending {
		if err := w.signal(); err != nil {
			return err
		}
		w.pending = true
	}
	return nil
}

// consume returns the generation served by this notification, or zero if it
// did not acknowledge a pending wake.
func (w *applicationWake) consume() uint64 {
	w.mu.Lock()
	defer w.mu.Unlock()
	if !w.pending {
		return 0
	}
	w.pending = false
	w.served++
	return w.served
}

type callbackKind uint8

const (
	ordinaryCallback callbackKind = iota
	completionCallback
	closeCallback
	callbackKinds
)

type applicationCallback struct {
	fn         func() error
	generation uint64
	kind       callbackKind
}

// applicationMailbox preserves the standalone mailbox's admission and close
// contract. It additionally limits a drain and honors the shared wake cutoff.
type applicationMailbox struct {
	wake       *applicationWake
	queue      [applicationMailboxCapacity + applicationCompletionCapacity + applicationCloseCapacity]applicationCallback
	head, size int
	counts     [callbackKinds]int
	closed     bool
}

func (m *applicationMailbox) Post(fn func() error) error {
	return m.post(fn, ordinaryCallback)
}

// PostCompletion reserves one slot for the window's pending picker.
// Keep the result in FIFO order even when all ordinary slots are full.
func (m *applicationMailbox) PostCompletion(fn func() error) error {
	return m.post(fn, completionCallback)
}

// PostClose queues a close action in FIFO order using one of two slots
// reserved independently of ordinary callbacks and picker results.
func (m *applicationMailbox) PostClose(fn func() error) error {
	return m.post(fn, closeCallback)
}

// CancelClose removes superseded close actions without moving later work
// ahead of earlier posts. Only the UI thread calls it, before a native
// request or when discarding a reply queued during the current handler.
func (m *applicationMailbox) CancelClose() {
	m.wake.mu.Lock()
	defer m.wake.mu.Unlock()
	if m.counts[closeCallback] == 0 {
		return
	}
	kept := 0
	for i := range m.size {
		pos := (m.head + i) % len(m.queue)
		cb := m.queue[pos]
		if cb.kind != closeCallback {
			m.queue[(m.head+kept)%len(m.queue)] = cb
			kept++
		}
	}
	for i := kept; i < m.size; i++ {
		m.queue[(m.head+i)%len(m.queue)] = applicationCallback{}
	}
	m.size = kept
	m.counts[closeCallback] = 0
}

func (m *applicationMailbox) post(fn func() error, kind callbackKind) error {
	m.wake.mu.Lock()
	defer m.wake.mu.Unlock()
	limits := [callbackKinds]int{
		ordinaryCallback:   applicationMailboxCapacity,
		completionCallback: applicationCompletionCapacity,
		closeCallback:      applicationCloseCapacity,
	}
	switch {
	case m.closed:
		return mailbox.ErrClosed
	case fn == nil:
		return mailbox.ErrNilCallback
	case m.counts[kind] == limits[kind]:
		return mailbox.ErrFull
	}
	if err := m.wake.notifyLocked(); err != nil {
		return fmt.Errorf("mailbox: wake after post: %w", err)
	}
	// The mutex prevents consume from advancing the generation until the
	// callback has been published, even if the notification arrives first.
	tail := (m.head + m.size) % len(m.queue)
	m.queue[tail] = applicationCallback{fn: fn, generation: m.wake.served + 1, kind: kind}
	m.size++
	m.counts[kind]++
	return nil
}

func (m *applicationMailbox) Close() error {
	m.wake.mu.Lock()
	defer m.wake.mu.Unlock()
	if m.closed {
		return nil
	}
	if err := m.wake.notifyLocked(); err != nil {
		return fmt.Errorf("mailbox: wake after close: %w", err)
	}
	m.stopLocked()
	return nil
}

func (m *applicationMailbox) Claim() bool {
	m.wake.mu.Lock()
	defer m.wake.mu.Unlock()
	return !m.closed
}

func (m *applicationMailbox) Stop() {
	m.wake.mu.Lock()
	defer m.wake.mu.Unlock()
	m.stopLocked()
}

func (m *applicationMailbox) stopLocked() {
	m.closed = true
	clear(m.queue[:])
	m.head, m.size = 0, 0
	clear(m.counts[:])
}

func (m *applicationMailbox) ready() bool {
	m.wake.mu.Lock()
	defer m.wake.mu.Unlock()
	return m.readyLocked()
}

// hasPending includes callbacks admitted for a later wake generation.
func (m *applicationMailbox) hasPending() bool {
	m.wake.mu.Lock()
	defer m.wake.mu.Unlock()
	return m.size != 0
}

func (m *applicationMailbox) readyLocked() bool {
	return m.size != 0 && m.queue[m.head].generation <= m.wake.served
}

func (m *applicationMailbox) Drain() (quit bool, err error) {
	for range applicationCallbackBatch {
		m.wake.mu.Lock()
		if !m.readyLocked() {
			closed := m.closed
			m.wake.mu.Unlock()
			return closed, nil
		}
		// Claiming this callback starts it for cancellation purposes.
		cb := m.queue[m.head]
		m.counts[cb.kind]--
		m.queue[m.head] = applicationCallback{}
		m.head = (m.head + 1) % len(m.queue)
		m.size--
		m.wake.mu.Unlock()
		if err := cb.fn(); err != nil {
			m.Stop()
			return false, fmt.Errorf("mailbox: callback failed: %w", err)
		}
	}
	m.wake.mu.Lock()
	defer m.wake.mu.Unlock()
	return m.closed, nil
}
