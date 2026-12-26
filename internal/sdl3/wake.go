package sdl3

import (
	"cmp"
	"errors"
	"fmt"
	"runtime"
	"unsafe"

	"github.com/jupiterrider/purego-sdl3/sdl"
)

// Wake queues a notification for the event loop. It can run from any goroutine,
// including during Close; once shutdown disables wakes it returns an error.
// Publish any associated work before calling Wake: pending wakes are coalesced.
func (p *Platform) Wake() error {
	if p.session == nil {
		return errors.New("sdl3: Platform is closed")
	}
	return p.session.wake(p)
}

// Wake queues one session-wide notification. It is safe from any goroutine
// and rejects wakes once session shutdown begins. Publish work before waking.
func (s *Session) Wake() error { return s.wake(nil) }

func (s *Session) wake(p *Platform) error {
	s.wakeMu.Lock()
	defer s.wakeMu.Unlock()

	typ := s.wakeEvent
	if p != nil && (!p.wakeEnabled || typ == 0) {
		return errors.New("sdl3: Platform is closed")
	}
	if typ == 0 {
		return errors.New("sdl3: Session is closed")
	}
	// Use the queue itself as the pending state. If the consumer removes the
	// event before this check, we enqueue again; otherwise it will see that wake.
	if sdl.HasEvent(typ) {
		return nil
	}

	// SDL stores errors per OS thread. The event carries only its registered
	// type, and adding it directly bypasses filters and still wakes SDL's wait.
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	sdl.ClearError()
	var raw sdl.Event
	*(*sdl.EventType)(unsafe.Pointer(&raw)) = typ
	if sdl.PeepEvents(&raw, 1, sdl.AddEvent, sdl.EventFirst, sdl.EventLast) != 1 {
		return fmt.Errorf("sdl3: queue wake event: %s", cmp.Or(sdl.GetError(), "event not added"))
	}
	return nil
}
