package window

import (
	"time"

	"github.com/metalgrid/weld/internal/viewport"
	"github.com/metalgrid/weld/ui"
)

const dragScrollKey = "drag-scroll"

// Keep the pending tick when the pointer moves. Constant motion must not
// postpone scrolling. Stop when no viewport can move under this point.
func (w *window) scheduleDragScroll(g *dragGesture, now time.Time) {
	g.scrollPending = w.schedule(dragScrollKey, now.Add(16*time.Millisecond), func(t time.Time) error {
		g.scrollPending = false
		if !w.dragCurrent(g) {
			return nil
		}
		if visible, err := w.layoutForInput(); !visible || err != nil {
			return err
		}
		if !w.dragCurrent(g) || !w.scrollAt(w.root, g.position, 0) {
			return nil
		}
		w.invalidate()
		if visible, err := w.layoutForInput(); !visible || err != nil {
			return err
		}
		w.hoverDrag(g, g.position, t)
		return nil
	})
}

func (g *dragGesture) stopScroll() {
	if g.scrollPending {
		g.receiver.deadlines.Cancel(dragScrollKey)
		g.scrollPending = false
	}
}

// Give the innermost viewport the first opportunity to scroll.
func (w *window) scrollAt(e ui.Element, p ui.Point, depth int) bool {
	if e == nil || depth >= maxInputDepth || !w.targetEligible(e.ID()) {
		return false
	}
	child, local := viewport.Hit[ui.Rect](e, p)
	return w.scrollAt(child, local, depth+1) || viewport.AutoScroll[ui.Rect](e, p)
}
