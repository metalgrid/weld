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

// Only the application-private value participates in S3c. A zero ID leaves
// the existing local gesture and offer intact.
func (g *dragGesture) startNative(data ui.DragData) bool {
	p, ok := g.origin.platform.(drag.Native)
	if !ok || data.Value == nil {
		return false
	}
	private := ui.DragData{Value: data.Value, Actions: data.Actions}
	g.takingOver = true
	id := p.StartDrag(private)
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
	g.offer = drag.Offer(private)
	if !g.valid() {
		g.cancel()
	}
	return true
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
	g.stopScroll()
	g.receiver.invalidate()
	g.receiver = nil
	g.negotiated = ui.DropChoice{}
	g.clear()
}

func (w *window) routeDrag(event drag.Event) error {
	g := w.drags.active
	if g == nil || !g.live() || event.ID == 0 || g.nativeID != event.ID || g.releasing {
		return nil
	}
	if event.Phase == drag.Cancel {
		if w == g.origin {
			// The compositor already ended this session.
			g.nativeID = 0
			g.cancel()
		}
		return nil
	}
	if _, ok := w.platform.(drag.Native); !ok || g.updating && event.Phase != drag.Release {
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
				// A queued SDL release must not revive a press from before Enter.
				w.cancelPointer()
			}
			g.receiver, g.receiverLayer = w, w.layerRevision()
		}
	case drag.Motion, drag.Leave, drag.Release:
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

	if event.Phase == drag.Release {
		g.releasing = true
		// Ineligible windows and layout failure still owe the verified release
		// a reply. Cancel sends Finish(false) until commit detaches the gesture.
		defer g.cancel()
		if !w.dragCurrent(g) {
			return nil
		}
		g.clear()
		w.invalidate()
	}
	if !w.dragCurrent(g) {
		return nil
	}
	if visible, err := w.layoutForInput(); !visible || err != nil {
		g.cancel()
		return err
	}
	if event.Phase == drag.Release {
		w.commitDrag(g, event.At)
	} else {
		w.hoverDrag(g, event.At, time.Now())
	}
	return nil
}
