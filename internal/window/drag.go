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

type dragState struct {
	active *dragGesture // Only one gesture may use the application thread's drag slot.
}

type dragHit struct {
	hooks *drag.Hooks
	id    ui.ID
	at    ui.Point
}

func (h dragHit) sameTarget(other dragHit) bool { return h.hooks == other.hooks && h.id == other.id }

type dragGesture struct {
	state                      *dragState
	origin, receiver           *window
	originLayer, receiverLayer uint64
	source, target             dragHit
	down, position             ui.Point
	button                     sdl3.PointerButton
	offer                      ui.DragOffer
	choice                     ui.DropChoice
	started, scrollPending     bool

	nativeID     uint64
	takingOver   bool
	releasing    bool // A verified Receive or Release must be answered with Finish, not Cancel.
	updating     bool
	detached     bool
	receiveLimit int64 // Positive only after the negotiated target has been frozen.
	negotiated   ui.DropChoice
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

func (w *window) dragParticipant() *dragGesture {
	if g := w.drags.active; g != nil && g.live() && (g.origin == w || g.receiver == w) {
		return g
	}
	return w.gesture
}

func (w *window) cancelDrag() {
	if g := w.dragParticipant(); g != nil {
		g.cancel()
	}
}

func (g *dragGesture) live() bool { return !g.detached }

func (g *dragGesture) detach() {
	g.detached = true
	if g.origin != nil {
		g.origin.gesture = nil
		g.origin.invalidate()
	}
	if g.receiver != nil {
		g.stopScroll()
		g.receiver.invalidate()
	}
}

func (g *dragGesture) retire() {
	if g.state.active == g {
		g.state.active = nil
	}
}

func (g *dragGesture) cancel() {
	if !g.live() {
		return
	}
	g.detach()
	result := ui.DragResult{Status: ui.DragCancelled}
	if g.nativeID != 0 {
		result = g.cancelNative()
	}
	g.conclude(result)
}

func (g *dragGesture) conclude(result ui.DragResult) {
	g.retire()
	if g.started {
		defer g.end(result)
	}
	g.clear()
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

func (g *dragGesture) eligibleIn(w *window) bool {
	if !w.mailbox.Claim() || w.frameHidden {
		return false
	}
	layer := w.layerRevision()
	return (w != g.origin || layer == g.originLayer && w.targetEligible(g.source.id)) &&
		(w != g.receiver || layer == g.receiverLayer && (g.target.hooks == nil || w.targetEligible(g.target.id)))
}

// A callback in either window can hide or disable controls before that window's
// next normal reconciliation. Check both trees before using a retained hook.
func (g *dragGesture) valid() bool {
	if !g.live() || g.origin != nil && !g.origin.mailbox.Claim() || g.receiver != nil && !g.receiver.mailbox.Claim() {
		return false
	}
	if g.origin != nil {
		g.origin.input.refresh(&g.origin.router)
	}
	if g.receiver != nil && g.receiver != g.origin {
		g.receiver.input.refresh(&g.receiver.router)
	}
	return g.live() && (g.origin == nil || g.eligibleIn(g.origin)) && (g.receiver == nil || g.eligibleIn(g.receiver))
}

func (w *window) dragCurrent(g *dragGesture) bool {
	if g.receiver != w || !g.live() {
		return false
	}
	if !g.valid() {
		g.cancel()
		return false
	}
	return g.receiver == w
}

func (w *window) dragInput(e ui.Event, r sdl3.EventResult) bool {
	g := w.gesture
	switch e.Type {
	case ui.EventPointerDown:
		w.cancelDrag()
		if w.drags.active == nil && w.gesture == nil && r.PointerButton.Button == uint8(sdl.ButtonLeft) {
			if source := w.dragHit(e.Pointer, true); source.hooks != nil {
				w.gesture = &dragGesture{state: w.drags, origin: w, originLayer: w.layerRevision(), source: source, down: e.Pointer, button: r.PointerButton}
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
		if r.PointerButton.Device != g.button.Device || g.updating || g.releasing {
			return true
		}
	default:
		return false
	}
	release := e.Type == ui.EventPointerUp
	if !g.started {
		if release {
			g.cancel()
			return false
		}
		dx, dy := e.Pointer.X-g.down.X, e.Pointer.Y-g.down.Y
		if dx*dx+dy*dy < dragThreshold*dragThreshold {
			return false
		}
		if w.drags.active != nil || !g.valid() {
			w.cancelPointer()
			return true
		}
		if !g.begin() {
			return false
		}
		if g.nativeID != 0 {
			return true
		}
	}
	if release {
		g.releasing = true
		w.commitDrag(g, e.Pointer, nil)
	} else {
		w.hoverDrag(g, e.Pointer, time.Now())
	}
	return true
}

// Begin can retire its own source. A successful Begin still owns one End,
// but it must not start native capture against the retired tree.
func (g *dragGesture) begin() bool {
	w := g.origin
	w.drags.active = g
	g.updating = true
	defer func() { g.updating = false }()
	data, ok := g.source.hooks.Begin(g.source.at)
	if !ok {
		g.cancel()
		return false
	}
	if !g.live() {
		g.end(ui.DragResult{Status: ui.DragCancelled})
		return true
	}
	g.started = true
	// Retire the child's click before the compositor can synthesize button up.
	w.resetPointer()
	if !g.valid() {
		g.cancel()
		return true
	}
	g.offer = drag.Offer(data)
	if g.startNative(data) {
		return true
	}
	g.receiver, g.receiverLayer = w, g.originLayer
	return true
}

func (w *window) acceptDrag(g *dragGesture, p ui.Point) (dragHit, ui.DropChoice) {
	if !(ui.Rect{Width: w.viewport.Width, Height: w.viewport.Height}).Contains(p) {
		return dragHit{}, ui.DropChoice{}
	}
	hit := w.dragHit(p, false)
	if hit.hooks != nil && w.dragHitCurrent(g, hit) {
		choice := hit.hooks.Accept(g.offer, hit.at)
		if (choice.Format == "" || g.nativeID != 0) && drag.Allows(g.offer, choice) {
			return hit, choice
		}
	}
	return dragHit{}, ui.DropChoice{}
}

func (w *window) hoverDrag(g *dragGesture, p ui.Point, now time.Time) {
	if !w.dragCurrent(g) {
		return
	}
	g.updating = true
	defer func() { g.updating = false }()
	g.position = p
	hit, choice := w.acceptDrag(g, p)
	if !w.dragHitCurrent(g, hit) {
		return
	}
	if hit.hooks != g.target.hooks || choice != g.choice {
		g.clear()
		if !w.dragHitCurrent(g, hit) {
			return
		}
	}
	w.invalidate()
	changed := hit != g.target
	g.target, g.choice = hit, choice
	if changed && hit.hooks != nil && hit.hooks.Feedback != nil {
		hit.hooks.Feedback(hit.at, choice)
	}
	if !w.dragCurrent(g) {
		return
	}
	if g.nativeID != 0 {
		g.negotiated = choice
		w.platform.(drag.Native).ChooseDrag(g.nativeID, choice)
	}
	if !g.scrollPending && w.dragCurrent(g) {
		w.scheduleDragScroll(g, now)
	}
}

func (w *window) dragHitCurrent(g *dragGesture, hit dragHit) bool {
	if !w.dragCurrent(g) {
		return false
	}
	if hit.hooks != nil && !w.targetEligible(hit.id) {
		g.cancel()
		return false
	}
	return true
}

func (w *window) commitDrag(g *dragGesture, p ui.Point, data []byte) {
	if !w.dragCurrent(g) {
		return
	}
	negotiated := g.target
	g.clear()
	if !w.dragCurrent(g) {
		return
	}
	hit, choice := w.acceptDrag(g, p)
	if !w.dragHitCurrent(g, hit) {
		return
	}
	if hit.hooks == nil || g.nativeID != 0 && (choice != g.negotiated || !hit.sameTarget(negotiated) || hit != w.dragHit(p, false)) {
		g.cancel()
		return
	}
	if choice.Format != "" && (g.receiveLimit == 0 || int64(len(data)) > g.receiveLimit) {
		g.cancel()
		return
	}
	// Once commit starts, reentrant Close or scope changes cannot retract it.
	// Keep the application slot occupied until the transport gets its answer.
	g.detach()
	result := ui.DragResult{Status: ui.DragCancelled}
	defer func() {
		if g.nativeID != 0 {
			w.platform.(drag.Native).FinishDrag(g.nativeID, result.Status == ui.DragCompleted)
		}
		g.conclude(result)
	}()
	var drop ui.Drop
	if choice.Format != "" {
		var err error
		drop, err = drag.DecodeLimit(choice.Format, data, g.receiveLimit)
		if err != nil {
			result = ui.DragResult{Status: ui.DragFailed, Err: err}
			return
		}
	}
	drop.At, drop.Offer, drop.Choice = hit.at, g.offer, choice
	if err := hit.hooks.Drop(drop); err != nil {
		result = ui.DragResult{Status: ui.DragFailed, Err: err}
	} else {
		result = ui.DragResult{Action: choice.Action, Status: ui.DragCompleted}
	}
}
