// Package mailbox queues callbacks for a single UI thread without owning its event loop.
package mailbox

import (
	"errors"
	"fmt"
	"sync"
)

const (
	capacity           = 256
	completionCapacity = 1
	closeCapacity      = 2
)

type callbackKind uint8

const (
	ordinaryCallback callbackKind = iota
	completionCallback
	closeCallback
	callbackKinds
)

type callback struct {
	fn   func() error
	kind callbackKind
}

var (
	// ErrFull reports that all pending slots for the requested callback kind are occupied.
	ErrFull = errors.New("mailbox: callback queue is full")
	// ErrClosed reports that the mailbox no longer accepts callbacks.
	ErrClosed = errors.New("mailbox: closed")
	// ErrNilCallback reports an attempt to post a nil callback.
	ErrNilCallback = errors.New("mailbox: nil callback")
)

// Mailbox hands callbacks from concurrent producers to a single UI thread.
// A Mailbox must not be copied. Its zero value is closed.
type Mailbox struct {
	mu         sync.Mutex
	wake       func() error
	open       bool
	queue      [capacity + completionCapacity + closeCapacity]callback
	head, size int
	counts     [callbackKinds]int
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
	return m.post(fn, ordinaryCallback)
}

// PostCompletion admits one picker result even when ordinary slots are full.
func (m *Mailbox) PostCompletion(fn func() error) error {
	return m.post(fn, completionCallback)
}

// PostClose queues a close action in FIFO order using one of two slots
// reserved independently of ordinary callbacks and picker results.
func (m *Mailbox) PostClose(fn func() error) error {
	return m.post(fn, closeCallback)
}

// CancelClose removes superseded close actions without moving later work
// ahead of earlier posts. Only the UI thread calls it, before a native
// request or when discarding a reply queued during the current handler.
func (m *Mailbox) CancelClose() {
	m.mu.Lock()
	defer m.mu.Unlock()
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
		m.queue[(m.head+i)%len(m.queue)] = callback{}
	}
	m.size = kept
	m.counts[closeCallback] = 0
}

func (m *Mailbox) post(fn func() error, kind callbackKind) error {
	m.mu.Lock()
	if !m.open {
		m.mu.Unlock()
		return ErrClosed
	}
	if fn == nil {
		m.mu.Unlock()
		return ErrNilCallback
	}
	limits := [callbackKinds]int{ordinaryCallback: capacity, completionCallback: completionCapacity, closeCallback: closeCapacity}
	if m.counts[kind] == limits[kind] {
		m.mu.Unlock()
		return ErrFull
	}

	// Publish before waking, but keep the UI thread and other producers from
	// observing the new entry until the wake succeeds.
	tail := (m.head + m.size) % len(m.queue)
	m.queue[tail] = callback{fn: fn, kind: kind}
	m.size++
	err := m.wake()
	if err != nil {
		m.size--
		m.queue[tail] = callback{}
	} else {
		m.counts[kind]++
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
		cb := m.queue[m.head]
		m.counts[cb.kind]--
		m.queue[m.head] = callback{}
		m.head = (m.head + 1) % len(m.queue)
		m.size--
		m.mu.Unlock()

		if err := cb.fn(); err != nil {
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
	m.head, m.size = 0, 0
	clear(m.counts[:])
}
