package window

import (
	"time"

	"github.com/jupiterrider/purego-sdl3/sdl"
	"github.com/metalgrid/weld/internal/drag"
	"github.com/metalgrid/weld/internal/sdl3"
	"github.com/metalgrid/weld/internal/viewport"
	"github.com/metalgrid/weld/ui"
)

const dragThreshold = 6

type dragHit struct {
	hooks *drag.Hooks
	id    ui.ID
	at    ui.Point
}

type dragGesture struct {
	source, target dragHit
	down           ui.Point
	button         sdl3.PointerButton
	offer          ui.DragOffer
	choice         ui.DropChoice
	started        bool
	position       ui.Point
	scrollPending  bool
}

// Follow the same front children and translations as pointer dispatch.
func (w *window) dragHit(at ui.Point, source bool) dragHit {
	var hit dragHit
	child := w.root
	for depth := 0; child != nil && depth < maxInputDepth; depth++ {
		if !w.targetEligible(child.ID()) || w.router.Disabled(child.ID()) {
			return dragHit{}
		}
		if h := drag.Of(child); h != nil {
			if source && h.Begin != nil || !source && h.Accept != nil && h.Drop != nil {
				hit = dragHit{hooks: h, id: child.ID(), at: at}
			}
		}
		child, at = viewport.Hit[ui.Rect](child, at)
	}
	return hit
}

func (w *window) cancelDrag() {
	g := w.gesture
	w.gesture = nil
	if g != nil && g.scrollPending {
		w.deadlines.Cancel(dragScrollKey)
	}
	if g != nil && g.started {
		g.clear()
		g.end(ui.DragResult{Status: ui.DragCancelled})
		w.invalidate()
	}
}

func (g *dragGesture) clear() {
	old := g.target
	g.target = dragHit{}
	g.choice = ui.DropChoice{}
	if old.hooks != nil && old.hooks.Feedback != nil {
		old.hooks.Feedback(old.at, ui.DropChoice{})
	}
}

func (g *dragGesture) end(result ui.DragResult) {
	if g.source.hooks.End != nil {
		g.source.hooks.End(result)
	}
}

func (w *window) dragCurrent(g *dragGesture) bool {
	return w.gesture == g && w.mailbox.Claim() && w.layerRevision() == w.layers.revision && w.targetEligible(g.source.id)
}

func (w *window) dragInput(e ui.Event, r sdl3.EventResult) bool {
	g := w.gesture
	switch e.Type {
	case ui.EventPointerDown:
		w.cancelDrag()
		if r.PointerButton.Button == uint8(sdl.ButtonLeft) {
			if source := w.dragHit(e.Pointer, true); source.hooks != nil {
				w.gesture = &dragGesture{source: source, down: e.Pointer, button: r.PointerButton}
			}
		}
		return false
	case ui.EventKeyDown:
		if g != nil && g.started && e.Key == "Escape" {
			w.cancelPointer()
			return true
		}
		return false
	case ui.EventPointerMove, ui.EventPointerUp:
		if g == nil {
			return false
		}
		if r.PointerButton.Device != g.button.Device {
			return true
		}
	default:
		return false
	}
	release := e.Type == ui.EventPointerUp
	if !g.started {
		if release {
			w.gesture = nil
			return false
		}
		dx, dy := e.Pointer.X-g.down.X, e.Pointer.Y-g.down.Y
		if dx*dx+dy*dy < dragThreshold*dragThreshold {
			return false
		}
		if !w.dragCurrent(g) {
			w.cancelPointer()
			return true
		}
		data, ok := g.source.hooks.Begin(g.source.at)
		if !ok {
			w.gesture = nil
			return false
		}
		g.started = true
		g.offer = drag.Offer(data)
		// Retire the child's click before the first drag update.
		w.router.CancelPointer()
		w.pointerDown = false
		w.invalidate()
	}
	if !w.dragCurrent(g) {
		w.cancelDrag()
		return true
	}
	g.position = e.Pointer
	w.updateDrag(g, e.Pointer, release)
	if !release && w.dragCurrent(g) && !g.scrollPending {
		w.scheduleDragScroll(g, time.Now())
	}
	return true
}

func (w *window) updateDrag(g *dragGesture, p ui.Point, release bool) {
	var hit dragHit
	var choice ui.DropChoice
	if (ui.Rect{Width: w.viewport.Width, Height: w.viewport.Height}).Contains(p) {
		hit = w.dragHit(p, false)
		if hit.hooks != nil {
			choice = hit.hooks.Accept(g.offer, hit.at)
			if choice.Format != "" || !drag.Allows(g.offer, choice) {
				hit = dragHit{}
				choice = ui.DropChoice{}
			}
		}
	}
	if !w.dragCurrent(g) {
		w.cancelDrag()
		return
	}
	if release || hit.hooks != g.target.hooks || choice != g.choice {
		g.clear()
		if !w.dragCurrent(g) {
			w.cancelDrag()
			return
		}
	}
	w.invalidate()
	if !release {
		changed := hit != g.target
		g.target, g.choice = hit, choice
		if changed && hit.hooks != nil && hit.hooks.Feedback != nil {
			hit.hooks.Feedback(hit.at, choice)
		}
		return
	}
	w.gesture = nil
	if g.scrollPending {
		w.deadlines.Cancel(dragScrollKey)
	}
	if hit.hooks == nil {
		g.end(ui.DragResult{Status: ui.DragCancelled})
		return
	}
	err := hit.hooks.Drop(ui.Drop{At: hit.at, Offer: g.offer, Choice: choice})
	if err != nil {
		g.end(ui.DragResult{Status: ui.DragFailed, Err: err})
		return
	}
	g.end(ui.DragResult{Action: choice.Action, Status: ui.DragCompleted})
}
