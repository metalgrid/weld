//go:build linux && !android

package notify

import (
	"slices"
	"sync"

	"github.com/godbus/dbus/v5"
)

// Before the first Notify reply, even the ID is unknown. The service can
// broadcast closures of unrelated notifications; bound that temporary backlog
// and fail rather than silently dropping a potentially matching signal.
const earlySignalLimit = 256

type notificationSignal struct {
	id     uint32
	key    string
	closed bool
}

// The godbus reader calls DeliverSignal synchronously, so signals already
// received before an RPC reply are visible when the worker handles that reply.
// The reader never calls emit and does not wait for the worker to consume events.
type notificationSignals struct {
	mu              sync.Mutex
	wake            chan struct{}
	lastOwnerChange dbus.Sequence
	owner           string
	ownerLost       func()
	lost            bool
	armed           bool
	id              uint32
	keys            map[string]int
	closed          bool
	overflow        bool
	queue           []notificationSignal
}

func (s *notificationSignals) bind(owner string, sequence dbus.Sequence, lost func()) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.lastOwnerChange > sequence {
		return false
	}
	s.owner, s.ownerLost = owner, lost
	return true
}

func (s *notificationSignals) arm(keys map[string]int) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.lost || s.closed || s.overflow {
		return false
	}
	s.armed, s.keys = true, keys
	return true
}

func (s *notificationSignals) confirm(id uint32) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.id != 0 {
		return
	}
	s.id = id
	s.queue = slices.DeleteFunc(s.queue, func(event notificationSignal) bool { return event.id != id })
	for _, event := range s.queue {
		if event.closed {
			s.closed = true
		} else {
			s.keys = nil // The candidate action is already queued for this ID.
		}
	}
}

func (s *notificationSignals) take() ([]notificationSignal, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	events := s.queue
	s.queue = nil
	return events, s.status()
}

func (s *notificationSignals) health() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.status()
}

func (s *notificationSignals) isClosed() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.closed
}

// status requires the lock to be held.
func (s *notificationSignals) status() error {
	switch {
	case s.lost:
		return ErrUnavailable
	case s.overflow:
		return ErrFailed
	default:
		return nil
	}
}

func (s *notificationSignals) DeliverSignal(_, _ string, signal *dbus.Signal) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.lost {
		return
	}
	if signal.Sender == busName && signal.Path == busPath && signal.Name == busName+".NameOwnerChanged" {
		if len(signal.Body) != 3 || signal.Body[0] != notificationName {
			return
		}
		old, oldOK := signal.Body[1].(string)
		new, newOK := signal.Body[2].(string)
		if !oldOK || !newOK || old == new {
			return
		}
		s.lastOwnerChange = signal.Sequence
		if s.owner != "" && old == s.owner {
			s.lost = true
			s.ownerLost()
			s.signalWorker()
		}
		return
	}
	if !s.armed || s.closed || signal.Sender != s.owner || signal.Path != notificationPath || len(signal.Body) != 2 {
		return
	}
	id, ok := signal.Body[0].(uint32)
	if !ok || id == 0 || (s.id != 0 && id != s.id) {
		return
	}
	event := notificationSignal{id: id}
	switch signal.Name {
	case notificationName + ".ActionInvoked":
		key, ok := signal.Body[1].(string)
		if !ok {
			return
		}
		if _, ok := s.keys[key]; !ok {
			return
		}
		event.key = key
		if s.id != 0 {
			s.keys = nil
		}
	case notificationName + ".NotificationClosed":
		if reason, ok := signal.Body[1].(uint32); !ok || reason < 1 || reason > 4 {
			return
		}
		event.closed = true
		if s.id != 0 {
			s.closed = true
		}
	default:
		return
	}
	if s.overflow {
		return // Still record a known closure, so withdrawal won't reuse its ID.
	}
	if s.id == 0 {
		for _, queued := range s.queue {
			if queued.id == id && (queued.closed || !event.closed) {
				return // One action per candidate ID, and no events after a close.
			}
		}
	}
	if len(s.queue) == earlySignalLimit {
		s.overflow = true
	} else {
		s.queue = append(s.queue, event)
	}
	s.signalWorker()
}

func (s *notificationSignals) signalWorker() {
	select {
	case s.wake <- struct{}{}:
	default:
	}
}
