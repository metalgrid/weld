// Package overlaygeom shares paint geometry with the overlay widgets without
// exposing origins or anchor reporting on the public paint API.
package overlaygeom

// Slot is embedded in the paint context through a private alias. It reads the
// live origin because styled layout can translate a child after setting its clip.
type Slot[C, P, R any] struct {
	view    func(C) (P, *R, bool)
	anchors map[any]R
}

func (s *Slot[C, P, R]) overlayPaintSlot() *Slot[C, P, R] { return s }

type context[C, P, R any] interface{ overlayPaintSlot() *Slot[C, P, R] }

// Bind gives the slot an accessor for the paint context's private geometry.
func Bind[C context[C, P, R], P, R any](ctx C, view func(C) (P, *R, bool)) {
	ctx.overlayPaintSlot().view = view
}

// Geometry returns the absolute origin and effective clip. An invalid clip
// remains invalid even if a later intersection hides the bad edge.
func Geometry[C context[C, P, R], P, R any](ctx C) (origin P, clip *R, valid bool) {
	if view := ctx.overlayPaintSlot().view; view != nil {
		return view(ctx)
	}
	return origin, nil, true // A zero-value PaintContext has no origin or clip.
}

// Collect starts a new ordered paint scope. Only subsequently created children
// can report into it. Reports are keyed by anchor identity, not by element ID.
func Collect[C context[C, P, R], P, R any](ctx C) {
	ctx.overlayPaintSlot().anchors = make(map[any]R)
}

// Recording reports whether the context is part of an anchor paint scope.
func Recording[C context[C, P, R], P, R any](ctx C) bool {
	return ctx.overlayPaintSlot().anchors != nil
}

// Report records an already translated, clipped anchor box. An unavailable
// anchor replaces any older report from the same scope.
func Report[C context[C, P, R], P, R any](ctx C, anchor any, rect R, visible bool) {
	anchors := ctx.overlayPaintSlot().anchors
	if !visible {
		delete(anchors, anchor)
	} else if anchors != nil {
		anchors[anchor] = rect
	}
}

// Lookup returns an anchor previously painted in this scope.
func Lookup[C context[C, P, R], P, R any](ctx C, anchor any) (R, bool) {
	rect, ok := ctx.overlayPaintSlot().anchors[anchor]
	return rect, ok
}
