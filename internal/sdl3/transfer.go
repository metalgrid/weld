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
	typ     sdl.EventType
	next    int32
	pending map[int32]SessionEvent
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
		var raw sdl.Event
		user := (*sdl.UserEvent)(unsafe.Pointer(&raw))
		user.Type = q.typ
		user.Code = q.next
		user.WindowID = p.windowID
		if sdl.PeepEvents(&raw, 1, sdl.AddEvent, sdl.EventFirst, sdl.EventLast) == 1 {
			q.pending[q.next] = SessionEvent{Target: p, Result: EventResult{Drag: &event}}
		}
		return
	}
}

func (s *Session) dequeueDrag(raw *sdl.Event) SessionEvent {
	user := raw.User()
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

func (p *Platform) CancelDrag(id uint64) {
	if p.session.transfer != nil {
		p.session.transfer.Cancel(id)
	}
}
