package widget

import (
	"github.com/metalgrid/weld/internal/viewport"
	"github.com/metalgrid/weld/ui"
)

// ScrollAxes specifies the directions in which content can overflow.
type ScrollAxes uint8

const (
	ScrollVertical ScrollAxes = 1 << iota
	ScrollHorizontal
	ScrollBoth = ScrollVertical | ScrollHorizontal
)

// ScrollView clips one child to a viewport and owns its scroll offsets.
type ScrollView struct {
	styleMetadata
	localViewport
	frame    scrollFrame
	drag     *scrollDrag
	id       ui.ID
	child    ui.Element
	axes     ScrollAxes
	x, y     ui.ScrollState
	viewport ui.Size
	content  ui.Size
}

// NewScrollView creates a vertically scrolling viewport.
func NewScrollView(id ui.ID, child ui.Element, style Style) *ScrollView {
	v := &ScrollView{id: id, child: child, axes: ScrollVertical, typeName: "scroll-view", defaultStyle: style}
	viewport.Bind(&v.localViewport, v.revealChild, v.scrollKey)
	viewport.BindHit(&v.localViewport, func(p ui.Point) (ui.Element, ui.Point) {
		if local, ok := v.childPoint(v.frame.local(p)); ok {
			return v.child, local
		}
		return nil, ui.Point{}
	})
	viewport.BindAutoScroll(&v.localViewport, v.dragAutoScroll)
	return v
}

// ID returns the routing key of the viewport.
func (v *ScrollView) ID() ui.ID { return v.id }

// TabStop makes overflowing documents reachable without a mouse.
func (v *ScrollView) TabStop() bool {
	return v.axes&ScrollVertical != 0 && v.content.Height > v.viewport.Height || v.axes&ScrollHorizontal != 0 && v.content.Width > v.viewport.Width
}

// IntrinsicSize leaves sizing to the parent without measuring the document.
func (*ScrollView) IntrinsicSize(*ui.LayoutContext) (ui.Size, error) { return ui.Size{}, nil }

// InputChildren keeps offscreen controls eligible for focus traversal.
func (v *ScrollView) InputChildren(yield func(ui.Element, bool) bool) {
	if v.child != nil {
		yield(v.child, true)
	}
}

// SetAxes enables the specified directions and resets disabled offsets.
// Zero disables scrolling. The next layout measures the child again.
func (v *ScrollView) SetAxes(axes ScrollAxes) {
	v.drag = nil
	v.axes = axes & ScrollBoth
	v.setBounds(v.content, v.viewport)
}

// Offset returns the logical position of the viewport in the content.
func (v *ScrollView) Offset() ui.Point {
	return ui.Point{X: v.x.Offset(), Y: v.y.Offset()}
}

// SetOffset clamps the requested position to the last layout bounds.
func (v *ScrollView) SetOffset(p ui.Point) {
	v.x.SetOffset(p.X)
	v.y.SetOffset(p.Y)
}

func (v *ScrollView) setBounds(content, viewport ui.Size) {
	v.content, v.viewport = content, viewport
	setAxisBounds(&v.x, v.axes&ScrollHorizontal != 0, content.Width, viewport.Width)
	setAxisBounds(&v.y, v.axes&ScrollVertical != 0, content.Height, viewport.Height)
}

func setAxisBounds(axis *ui.ScrollState, enabled bool, content, viewport float32) {
	if !enabled {
		*axis = ui.ScrollState{}
		return
	}
	// Both setters clamp. Restore the original position against the final pair.
	offset := axis.Offset()
	axis.SetContentSize(content)
	axis.SetViewportSize(viewport)
	axis.SetOffset(offset)
}

// ScrollIntoView reveals a rectangle in logical content coordinates.
// It aligns oversized targets at the start and ignores invalid or empty rectangles.
func (v *ScrollView) ScrollIntoView(r ui.Rect) {
	if r.Width <= 0 || r.Height <= 0 || !finiteDimension(r.X) || !finiteDimension(r.Y) || !finiteDimension(r.Width) || !finiteDimension(r.Height) {
		return
	}
	v.SetOffset(ui.Point{
		X: revealOffset(v.x.Offset(), v.viewport.Width, r.X, r.Width),
		Y: revealOffset(v.y.Offset(), v.viewport.Height, r.Y, r.Height),
	})
}

func (v *ScrollView) revealChild(id string, r ui.Rect) ui.Rect {
	if v.child == nil || string(v.child.ID()) != id {
		return ui.Rect{}
	}
	if r == (ui.Rect{}) {
		r.Width, r.Height = v.content.Width, v.content.Height
	}
	v.ScrollIntoView(r)
	p := v.frame.origin()
	r.X += p.X - v.x.Offset()
	r.Y += p.Y - v.y.Offset()
	r.Width = min(r.Width, v.viewport.Width)
	r.Height = min(r.Height, v.viewport.Height)
	return r
}

func revealOffset(offset, viewport, start, size float32) float32 {
	if size >= viewport || start < offset {
		return start
	}
	return max(offset, start-(viewport-size))
}
