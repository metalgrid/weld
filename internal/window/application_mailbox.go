package window

import (
	"fmt"
	"sync"

	"github.com/metalgrid/weld/internal/mailbox"
)

const (
	applicationMailboxCapacity = 256
	applicationCallbackBatch   = 16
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

type applicationCallback struct {
	fn         func() error
	generation uint64
}

// applicationMailbox preserves the standalone mailbox's admission and close
// contract. It additionally limits a drain and honors the shared wake cutoff.
type applicationMailbox struct {
	wake       *applicationWake
	queue      [applicationMailboxCapacity + 1]applicationCallback
	head, size int
	reserved   int // One plus the queued completion index, or zero.
	closed     bool
}

func (m *applicationMailbox) Post(fn func() error) error {
	return m.post(fn, false)
}

// PostCompletion reserves one slot for the window's pending picker.
// Keep the result in FIFO order even when all ordinary slots are full.
func (m *applicationMailbox) PostCompletion(fn func() error) error {
	return m.post(fn, true)
}

func (m *applicationMailbox) post(fn func() error, completion bool) error {
	m.wake.mu.Lock()
	defer m.wake.mu.Unlock()
	switch {
	case m.closed:
		return mailbox.ErrClosed
	case fn == nil:
		return mailbox.ErrNilCallback
	case completion && m.reserved != 0 || m.size == len(m.queue) || !completion && m.reserved == 0 && m.size == applicationMailboxCapacity:
		return mailbox.ErrFull
	}
	if err := m.wake.notifyLocked(); err != nil {
		return fmt.Errorf("mailbox: wake after post: %w", err)
	}
	// The mutex prevents consume from advancing the generation until the
	// callback has been published, even if the notification arrives first.
	tail := (m.head + m.size) % len(m.queue)
	if completion {
		m.reserved = tail + 1
	}
	m.queue[tail] = applicationCallback{fn: fn, generation: m.wake.served + 1}
	m.size++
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
	m.head, m.size, m.reserved = 0, 0, 0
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
		if m.head+1 == m.reserved {
			m.reserved = 0
		}
		fn := m.queue[m.head].fn
		m.queue[m.head] = applicationCallback{}
		m.head = (m.head + 1) % len(m.queue)
		m.size--
		m.wake.mu.Unlock()
		if err := fn(); err != nil {
			m.Stop()
			return false, fmt.Errorf("mailbox: callback failed: %w", err)
		}
	}
	m.wake.mu.Lock()
	defer m.wake.mu.Unlock()
	return m.closed, nil
}
