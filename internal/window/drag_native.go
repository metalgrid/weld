package window

import (
	"time"

	"github.com/metalgrid/weld/internal/drag"
	"github.com/metalgrid/weld/ui"
)

func (s *dragState) nativeActive() bool {
	g := s.active
	return g != nil && (g.nativeID != 0 || g.takingOver)
}

// A zero ID leaves the existing local gesture and offer intact.
func (g *dragGesture) startNative(data ui.DragData) bool {
	p, ok := g.origin.platform.(drag.Native)
	if !ok {
		return false
	}
	g.takingOver = true
	id := p.StartDrag(data)
	g.takingOver = false
	if !g.live() {
		if id != 0 {
			p.CancelDrag(id)
		}
		return true
	}
	if id == 0 {
		return false
	}
	g.nativeID = id
	if !g.valid() {
		g.cancel()
	}
	return true
}

func (g *dragGesture) cancelNative() ui.DragResult {
	if g.releasing || g.receiveLimit > 0 {
		g.receiver.platform.(drag.Native).FinishDrag(g.nativeID, false)
	} else if g.origin == nil {
		g.receiver.platform.(drag.Native).CancelDrag(g.nativeID)
	} else if p, ok := g.origin.platform.(interface{ CancelDragResult(uint64) ui.DragResult }); ok {
		return p.CancelDragResult(g.nativeID)
	} else {
		g.origin.platform.(drag.Native).CancelDrag(g.nativeID)
	}
	return ui.DragResult{Status: ui.DragCancelled}
}

func (w *window) consumeNativeDragInput(event ui.Event) bool {
	if !w.drags.nativeActive() {
		return false
	}
	switch event.Type {
	case ui.EventPointerDown, ui.EventPointerMove, ui.EventPointerUp:
		// SDL can synthesize button up as the compositor takes capture.
		return true
	case ui.EventKeyDown:
		if event.Key == "Escape" {
			w.drags.active.cancel()
			return true
		}
	}
	return false
}

func (g *dragGesture) leave() {
	if g.origin == nil {
		// The compositor already withdrew the foreign offer.
		g.nativeID = 0
		g.cancel()
		return
	}
	g.stopScroll()
	g.receiver.invalidate()
	g.receiver = nil
	g.negotiated = ui.DropChoice{}
	g.clear()
}

func (w *window) routeDrag(event drag.Event) error {
	if _, ok := w.platform.(drag.Native); !ok || event.ID == 0 {
		return nil
	}
	g := w.drags.active
	if g == nil && event.Phase == drag.Enter && event.Offer.Actions() != ui.DragNone {
		// A queued release must not revive a press from before native Enter.
		w.cancelPointer()
		if w.drags.active != nil || !w.mailbox.Claim() {
			return nil
		}
		g = &dragGesture{state: w.drags, nativeID: event.ID, offer: event.Offer, receiver: w, receiverLayer: w.layerRevision()}
		w.drags.active = g
	}
	if g == nil || !g.live() || g.nativeID != event.ID {
		return nil
	}
	switch event.Phase {
	case drag.Cancel:
		if w == g.origin || g.origin == nil && w == g.receiver {
			// The compositor already ended this session.
			g.nativeID = 0
			g.cancel()
		}
		return nil
	case drag.Complete:
		if w == g.origin && !g.releasing && (g.receiveLimit == 0 || event.Result.Status != ui.DragCompleted) {
			g.detach()
			g.conclude(event.Result)
		}
		return nil
	}
	if g.releasing || g.updating || g.receiveLimit > 0 && event.Phase != drag.Release {
		return nil
	}
	switch event.Phase {
	case drag.Enter:
		if g.receiver != w {
			if g.receiver != nil {
				g.leave()
			}
			if !g.live() {
				return nil
			}
			if err := w.reconcileInput(); err != nil {
				g.cancel()
				return err
			}
			if !g.live() {
				return nil
			}
			if w != g.origin {
				w.cancelPointer()
			}
			g.receiver, g.receiverLayer = w, w.layerRevision()
		}
	case drag.Motion, drag.Leave, drag.Receive, drag.Release:
		if g.receiver != w {
			return nil
		}
		if event.Phase == drag.Leave {
			g.leave()
			return nil
		}
	default:
		return nil
	}

	if event.Phase == drag.Receive || event.Phase == drag.Release {
		g.releasing = true
		// Layout and callback failures still owe the compositor a reply.
		defer func() {
			if g.releasing {
				g.cancel()
			}
		}()
	}
	if !w.dragCurrent(g) {
		return nil
	}
	if visible, err := w.layoutForInput(); !visible || err != nil {
		g.cancel()
		return err
	}
	switch event.Phase {
	case drag.Receive:
		w.receiveDrag(g, event.At)
	case drag.Release:
		w.commitDrag(g, event.At, event.Data)
	default:
		w.hoverDrag(g, event.At, time.Now())
	}
	return nil
}

func (w *window) receiveDrag(g *dragGesture, p ui.Point) {
	receiver, ok := w.platform.(drag.Receiver)
	if !ok || g.negotiated.Format == "" {
		return
	}
	hit, choice := w.acceptDrag(g, p)
	if !w.dragHitCurrent(g, hit) || !hit.sameTarget(g.target) || choice != g.negotiated || hit != w.dragHit(p, false) {
		return
	}
	limit := hit.hooks.MaxBytes
	if limit < 0 {
		return
	}
	if limit == 0 {
		limit = drag.DefaultLimit
	}
	// Keep the target and choice unchanged until the reader reports Release.
	g.stopScroll()
	g.receiveLimit = limit
	g.releasing = false
	receiver.ReceiveDrag(g.nativeID, limit)
}
