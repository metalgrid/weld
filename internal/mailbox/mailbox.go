// Package mailbox queues callbacks for a single UI thread without owning its event loop.
package mailbox

import (
	"errors"
	"fmt"
	"sync"
)

const capacity = 256

var (
	// ErrFull reports that all pending callback slots are occupied.
	ErrFull = errors.New("mailbox: callback queue is full")
	// ErrClosed reports that the mailbox no longer accepts callbacks.
	ErrClosed = errors.New("mailbox: closed")
	// ErrNilCallback reports an attempt to post a nil callback.
	ErrNilCallback = errors.New("mailbox: nil callback")
)

// Mailbox hands callbacks from concurrent producers to a single UI thread.
// A Mailbox must not be copied. Its zero value is closed.
type Mailbox struct {
	mu       sync.Mutex
	wake     func() error
	open     bool
	queue    [capacity + 1]func() error
	head     int
	size     int
	reserved int // One plus the queued completion index, or zero.
}

// New makes an open mailbox. The wake function is a required platform hook,
// not a user callback. It may coalesce notifications, but must not call back
// into the mailbox or wait for the UI thread to process a notification.
func New(wake func() error) *Mailbox {
	if wake == nil {
		panic("mailbox: nil wake function")
	}
	return &Mailbox{wake: wake, open: true}
}

// Post queues a callback and requests a wake. If waking fails, the callback
// is not accepted. The limit counts callbacks that have not yet started.
func (m *Mailbox) Post(fn func() error) error {
	return m.post(fn, false)
}

// PostCompletion admits one picker result even when ordinary slots are full.
func (m *Mailbox) PostCompletion(fn func() error) error {
	return m.post(fn, true)
}

func (m *Mailbox) post(fn func() error, completion bool) error {
	m.mu.Lock()
	if !m.open {
		m.mu.Unlock()
		return ErrClosed
	}
	if fn == nil {
		m.mu.Unlock()
		return ErrNilCallback
	}
	if completion && m.reserved != 0 || m.size == len(m.queue) || !completion && m.reserved == 0 && m.size == capacity {
		m.mu.Unlock()
		return ErrFull
	}

	// Publish before waking, but keep the UI thread and other producers from
	// observing the new entry until the wake succeeds.
	tail := (m.head + m.size) % len(m.queue)
	m.queue[tail] = fn
	m.size++
	err := m.wake()
	if err != nil {
		m.size--
		m.queue[tail] = nil
	} else if completion {
		m.reserved = tail + 1
	}
	m.mu.Unlock()
	if err != nil {
		return fmt.Errorf("mailbox: wake after post: %w", err)
	}
	return nil
}

// Close asks the UI thread to quit and cancels all unstarted callbacks. It
// needs no callback slot. A failed wake leaves the mailbox and queue unchanged
// so Close may be retried. Closing a stopped or closed mailbox is a no-op.
func (m *Mailbox) Close() error {
	m.mu.Lock()
	if !m.open {
		m.mu.Unlock()
		return nil
	}
	m.open = false
	err := m.wake()
	if err != nil {
		m.open = true
	} else {
		m.stopLocked()
	}
	m.mu.Unlock()
	if err != nil {
		return fmt.Errorf("mailbox: wake after close: %w", err)
	}
	return nil
}

// Claim starts unqueued work for cancellation purposes if the mailbox is
// still open. Close or Stop may cancel later claims, but an accepted claim
// may finish. The caller runs the work without holding the mailbox lock.
func (m *Mailbox) Claim() bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.open
}

// Drain runs the callbacks pending at entry, in FIFO order. Only the UI
// thread may call Drain, and it must not call it recursively. For a wake-driven
// drain, the event loop must consume the notification before entering Drain;
// posts during the drain can then request a wake for the next turn.
//
// A close or stop ends the batch with quit set. A callback error stops the
// mailbox and is returned instead of a graceful quit.
func (m *Mailbox) Drain() (quit bool, err error) {
	m.mu.Lock()
	for range m.size {
		if !m.open {
			break
		}
		// Claiming the entry starts it for cancellation purposes. Leave all
		// unclaimed entries in the ring so a concurrent close can clear them.
		if m.head+1 == m.reserved {
			m.reserved = 0
		}
		fn := m.queue[m.head]
		m.queue[m.head] = nil
		m.head = (m.head + 1) % len(m.queue)
		m.size--
		m.mu.Unlock()

		if err := fn(); err != nil {
			m.Stop()
			return false, fmt.Errorf("mailbox: callback failed: %w", err)
		}
		m.mu.Lock()
	}
	quit = !m.open
	m.mu.Unlock()
	return quit, nil
}

// Stop rejects new work and cancels all unstarted callbacks without waking
// the event loop. It is for teardown, not for requesting quit from a sleeping
// event loop. An already started callback may finish.
func (m *Mailbox) Stop() {
	m.mu.Lock()
	m.stopLocked()
	m.mu.Unlock()
}

func (m *Mailbox) stopLocked() {
	m.open = false
	m.wake = nil
	clear(m.queue[:])
	m.head, m.size, m.reserved = 0, 0, 0
}
