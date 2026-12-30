package widget

import (
	"errors"
	"fmt"

	"github.com/metalgrid/weld/internal/drag"
	"github.com/metalgrid/weld/internal/pointer"
	"github.com/metalgrid/weld/internal/viewport"
	"github.com/metalgrid/weld/ui"
)

// DragOptions supplies data when a drag starts and reports its final outcome.
type DragOptions struct {
	// Begin receives a source-local point. Returning false declines the drag.
	Begin func(at ui.Point) (ui.DragData, bool)
	// End is called once for each started drag.
	End func(ui.DragResult)
}

// DropOptions negotiates and receives one offered representation.
type DropOptions struct {
	// Accept inspects the offer at a target-local point without changing application state.
	Accept func(ui.DragOffer, ui.Point) ui.DropChoice
	// Feedback tracks the target-local point, even when the choice stays the same.
	// A zero choice clears the feedback.
	Feedback func(at ui.Point, choice ui.DropChoice)
	// Drop returns nil after accepting the change.
	Drop func(ui.Drop) error
	// MaxBytes limits incoming external data, not the contents of dropped files.
	// The default is 16 MiB.
	MaxBytes int64
}

type localDrag = drag.Slot

// DragSource lets a retained child participate in dragging without taking its input focus.
type DragSource struct {
	dragChild
	localDrag
}

// NewDragSource registers drag callbacks for the child's allocated area.
func NewDragSource(id ui.ID, child ui.Element, options DragOptions) *DragSource {
	s := &DragSource{id: id, child: child}
	drag.BindSource(&s.localDrag, options.Begin, options.End)
	return s
}

// DropTarget lets a retained child participate in dropping without taking its input focus.
type DropTarget struct {
	dragChild
	localDrag
}

// NewDropTarget registers drop callbacks for the child's allocated area.
func NewDropTarget(id ui.ID, child ui.Element, options DropOptions) *DropTarget {
	t := &DropTarget{id: id, child: child}
	drag.BindTarget(&t.localDrag, options.Accept, options.Feedback, options.Drop, options.MaxBytes)
	return t
}

type dragChild struct {
	localViewport
	id    ui.ID
	child ui.Element
	size  ui.Size
}

// ID returns the wrapper's stable element ID.
func (w *dragChild) ID() ui.ID { return w.id }

// Layout gives the wrapper the same allocation as its retained child.
func (w *dragChild) Layout(ctx *ui.LayoutContext, c ui.Constraints) (ui.Size, error) {
	if w.child == nil {
		return ui.Size{}, errors.New("widget: drag wrapper requires a child")
	}
	var child ui.LayoutContext
	if ctx != nil {
		child = *ctx
		child.Children = nil
	}
	size, err := w.child.Layout(&child, c)
	if err != nil {
		return ui.Size{}, fmt.Errorf("widget: layout drag wrapper child %q: %w", w.child.ID(), err)
	}
	size = size.Constrain(c)
	if !viewport.Probing(&child) {
		w.size = size
		viewport.Bind(&w.localViewport, w.revealChild, nil)
		viewport.BindHit(&w.localViewport, w.hit)
	}
	return size, nil
}

// Paint draws the child within the wrapper's allocated bounds.
func (w *dragChild) Paint(ctx *ui.PaintContext) {
	if w.child == nil {
		return
	}
	child := ctx.Child(ui.Point{})
	child.SetClip(w.bounds())
	w.child.Paint(child)
	ctx.Append(child.Commands())
}

// InputChildren exposes the retained child for independent routing and traversal.
func (w *dragChild) InputChildren(yield func(ui.Element, bool) bool) {
	if w.child != nil {
		yield(w.child, true)
	}
}

// CursorAt forwards cursor lookup in the child's unchanged local coordinates.
func (w *dragChild) CursorAt(p ui.Point) ui.Cursor { return pointer.CursorAt(w.hit(p)) }

// HandleEvent forwards positional input. The router sends keyboard and text
// events directly to the focused child and cancellation to the press owner.
func (w *dragChild) HandleEvent(ctx *ui.EventContext, event ui.Event) bool {
	if event.Target != w.id {
		return false
	}
	switch event.Type {
	case ui.EventPointerMove, ui.EventPointerDown, ui.EventPointerUp, ui.EventMouseWheel:
		child, local := w.hit(event.Pointer)
		if child != nil {
			event.Target, event.Pointer = child.ID(), local
			return ctx.HandleEvent(child, event)
		}
	}
	return false
}

func (w *dragChild) bounds() ui.Rect {
	return ui.Rect{Width: w.size.Width, Height: w.size.Height}
}

func (w *dragChild) hit(p ui.Point) (ui.Element, ui.Point) {
	if w.bounds().Contains(p) {
		return w.child, p
	}
	return nil, ui.Point{}
}

func (w *dragChild) revealChild(id string, local ui.Rect) ui.Rect {
	if w.child == nil || w.child.ID() != ui.ID(id) {
		return ui.Rect{}
	}
	if local == (ui.Rect{}) {
		return w.bounds()
	}
	return local
}
