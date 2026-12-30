package sdl3

import (
	"sync"
	"unsafe"

	"github.com/jupiterrider/purego-sdl3/sdl"
	"github.com/metalgrid/weld/internal/drag"
	"github.com/metalgrid/weld/ui"
)

var registerTransferEvent = sync.OnceValue(func() sdl.EventType { return sdl.EventType(sdl.RegisterEvents(1)) })

// Only integer tickets enter SDL's queue. Native callbacks must not run
// application code while SDL is dispatching Wayland events.
type transferQueue struct {
	typ          sdl.EventType
	next, posted int32
	pending      map[int32]SessionEvent
}

func (p *Platform) surface() uintptr {
	if p.window == nil {
		return 0
	}
	return uintptr(sdl.GetPointerProperty(sdl.GetWindowProperties(p.window), "SDL.window.wayland.surface", nil))
}

func (s *Session) queueDrag(surface uintptr, event drag.Event) {
	q := &s.transfers
	if q.typ == 0 || surface == 0 {
		return
	}
	for _, p := range s.platforms {
		if p.surface() != surface {
			continue
		}
		q.enqueue(p, event, postTransfer)
		return
	}
}

func postTransfer(raw *sdl.Event) bool {
	return sdl.PeepEvents(raw, 1, sdl.AddEvent, sdl.EventFirst, sdl.EventLast) == 1
}

func (q *transferQueue) enqueue(p *Platform, event drag.Event, post func(*sdl.Event) bool) {
	if q.pending == nil {
		q.pending = make(map[int32]SessionEvent)
	}
	if event.Phase == drag.Motion {
		last := q.pending[q.next]
		if last.Target == p && last.Result.Drag != nil && last.Result.Drag.ID == event.ID && last.Result.Drag.Phase == drag.Motion {
			*last.Result.Drag = event
			return
		}
	}
	q.next++
	q.pending[q.next] = SessionEvent{Target: p, Result: EventResult{Drag: &event}}
	q.retry(post)
}

// A full SDL queue still has events to dispatch. Retry in ticket order as
// the loop removes them. Do not lose a terminal event or its owned data.
func (q *transferQueue) retry(post func(*sdl.Event) bool) {
	for q.posted != q.next {
		code := q.posted + 1
		var raw sdl.Event
		// sdl.Event is a byte array and need not align with sdl.UserEvent.
		var user sdl.UserEvent
		user.Type = q.typ
		user.Code = code
		user.WindowID = q.pending[code].Target.windowID
		copy(raw[:], unsafe.Slice((*byte)(unsafe.Pointer(&user)), unsafe.Sizeof(user)))
		if !post(&raw) {
			return
		}
		q.posted = code
	}
}

func (s *Session) dequeueDrag(raw *sdl.Event) SessionEvent {
	var user sdl.UserEvent
	copy(unsafe.Slice((*byte)(unsafe.Pointer(&user)), unsafe.Sizeof(user)), raw[:])
	event := s.transfers.pending[user.Code]
	delete(s.transfers.pending, user.Code)
	if event.Target == nil || s.platforms[user.WindowID] != event.Target {
		return SessionEvent{}
	}
	return event
}

func (p *Platform) StartDrag(data ui.DragData) uint64 {
	if p.session == nil || p.session.transfer == nil || p.session.transfers.typ == 0 {
		return 0
	}
	return p.session.transfer.Start(p.surface(), data)
}

func (p *Platform) ChooseDrag(id uint64, choice ui.DropChoice) {
	if p.session.transfer != nil {
		p.session.transfer.Choose(p.surface(), id, choice)
	}
}

func (p *Platform) FinishDrag(id uint64, commit bool) {
	if p.session.transfer != nil {
		p.session.transfer.Finish(id, commit)
	}
}

func (p *Platform) ReceiveDrag(id uint64, limit int64) {
	if p.session.transfer != nil {
		p.session.transfer.Receive(p.surface(), id, limit)
	}
}

func (p *Platform) CancelDragResult(id uint64) ui.DragResult {
	if p.session.transfer != nil {
		return p.session.transfer.CancelResult(id)
	}
	return ui.DragResult{Status: ui.DragCancelled}
}

func (p *Platform) CancelDrag(id uint64) {
	if p.session.transfer != nil {
		p.session.transfer.Cancel(id)
	}
}
