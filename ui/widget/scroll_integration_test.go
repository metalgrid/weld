package widget

import (
	"fmt"
	"strings"
	"testing"

	"github.com/metalgrid/weld/internal/editor"
	"github.com/metalgrid/weld/ui"
	ginkgo "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

type scrollDocument struct {
	size  ui.Size
	hit   ui.Point
	calls int
}

func (*scrollDocument) ID() ui.ID { return "document" }
func (d *scrollDocument) Layout(_ *ui.LayoutContext, c ui.Constraints) (ui.Size, error) {
	d.calls++
	return d.size.Constrain(c), nil
}
func (d *scrollDocument) HandleEvent(_ *ui.EventContext, e ui.Event) bool {
	d.hit = e.Pointer
	return e.Type == ui.EventPointerDown
}
func (d *scrollDocument) CursorAt(p ui.Point) ui.Cursor { d.hit = p; return ui.CursorText }
func (d *scrollDocument) Paint(ctx *ui.PaintContext) {
	r := ui.Rect{X: 30.5, Y: 42.25, Width: 20, Height: 12}
	ctx.ReportAccessibilityBounds(d.ID(), r)
	ctx.ReportTextInputArea(ui.TextInputArea{Owner: d.ID(), Bounds: r, Cursor: 34.5})
	ctx.Add(ui.PaintCommand{Type: ui.PaintRect, Rect: r, Color: ui.Color{A: 255}})
	ctx.Add(ui.PaintCommand{Type: ui.PaintShadow, Rect: ui.Rect{X: 124, Y: 57, Width: 5, Height: 6}, Shadow: ui.Shadow{Blur: 4}, Color: ui.Color{A: 255}})
}

var _ = ginkgo.Describe("ScrollView integration", func() {
	var doc *scrollDocument
	var view *ScrollView
	var router ui.Router
	bounds := ui.Constraints{Max: ui.Size{Width: 100, Height: 80}}
	ginkgo.BeforeEach(func() {
		doc = &scrollDocument{size: ui.Size{Width: 200, Height: 240}}
		style := DefaultStyle()
		style.Padding = 0
		view = NewScrollView("view", doc, style)
		view.SetAxes(ScrollBoth)
		router = ui.Router{}
		Expect(router.Register(view)).To(Succeed())
		Expect(router.Register(doc)).To(Succeed())
	})
	ginkgo.It("uses one fractional translation for hits, paint, IME and accessibility", func() {
		Expect(view.IntrinsicSize(nil)).To(BeZero())
		Expect(doc.calls).To(BeZero())
		Expect(view.Layout(nil, bounds)).To(Equal(bounds.Max))
		view.SetOffset(ui.Point{X: 20.25, Y: 40.5})
		p := ui.Point{X: 10.25, Y: 1.75}
		Expect(view.CursorAt(p)).To(Equal(ui.CursorText))
		Expect(doc.hit).To(Equal(ui.Point{X: 30.5, Y: 42.25}))
		doc.hit = ui.Point{}
		Expect(router.Route(ui.Event{Target: view.ID(), Type: ui.EventPointerDown, Pointer: p})).To(BeTrue())
		Expect(doc.hit).To(Equal(ui.Point{X: 30.5, Y: 42.25}))
		paint := ui.NewPaintContext(ui.Point{X: 1, Y: 2})
		paint.EnableAccessibilityBounds()
		view.Paint(paint)
		want := ui.Rect{X: 11.25, Y: 3.75, Width: 20, Height: 12}
		rect, visible := paint.AccessibilityBounds(doc.ID())
		Expect(visible).To(BeTrue())
		Expect(rect).To(Equal(want))
		area, ok := paint.TextInputArea(doc.ID())
		Expect(ok).To(BeTrue())
		Expect(area.Bounds).To(Equal(want))
		Expect(area.Cursor).To(Equal(float32(15.25)))
		Expect(paint.Commands()[1].Rect).To(Equal(want))
		Expect(paint.Commands()[2].RenderClip()).To(HaveValue(Equal(ui.Rect{X: 1, Y: 2, Width: 84, Height: 64})))
		view.SetOffset(ui.Point{Y: 100})
		paint = ui.NewPaintContext(ui.Point{})
		paint.EnableAccessibilityBounds()
		view.Paint(paint)
		_, ok = paint.AccessibilityBounds(doc.ID())
		Expect(ok).To(BeFalse())
		_, ok = paint.TextInputArea(doc.ID())
		Expect(ok).To(BeFalse())
	})
	ginkgo.It("reserves CSS tracks only on overflow and captures a thumb outside the viewport", func() {
		paths := newFileThemePaths(`scroll-view::part(track){width: 10px; height: 8px; background-color: #445566;} scroll-view::part(thumb){height: 30px; cursor: ns-resize; background-color: #778899;}`, "", "")
		Expect(paths.load(view)).Error().NotTo(HaveOccurred())
		doc.size.Width = 95
		Expect(view.Layout(nil, bounds)).Error().NotTo(HaveOccurred())
		Expect(view.viewport).To(Equal(ui.Size{Width: 90, Height: 72}))
		bar, _ := view.bars()
		Expect(bar.thumb.Height).To(Equal(float32(30)))
		point := ui.Point{X: 93, Y: 8}
		Expect(view.CursorAt(point)).To(Equal(ui.CursorNSResize))
		Expect(router.Route(ui.Event{Target: view.ID(), Type: ui.EventPointerDown, Pointer: point})).To(BeTrue())
		Expect(ui.Cursor(editor.CapturedCursor(&router))).To(Equal(ui.CursorNSResize))
		Expect(router.Route(ui.Event{Target: view.ID(), Type: ui.EventPointerMove, Pointer: ui.Point{X: 400, Y: 29}})).To(BeTrue())
		Expect(view.Offset().Y).To(Equal(float32(84)))
		router.CancelPointer()
		Expect(editor.CapturedCursor(&router)).To(BeZero())
		Expect(view.Offset().Y).To(Equal(float32(84)))
		doc.size = ui.Size{Width: 95, Height: 72}
		Expect(view.Layout(nil, bounds)).Error().NotTo(HaveOccurred())
		Expect(view.viewport).To(Equal(bounds.Max))
		Expect(view.Offset()).To(BeZero())
	})
	ginkgo.DescribeTable("bounds document layouts through nested conditional gutters", func(grid bool, limit int) {
		var child ui.Element = doc
		var views []ui.Element
		var css strings.Builder
		for i := range 8 {
			id := fmt.Sprintf("level%d", i)
			bodyID := ui.ID("body" + id)
			var body ui.Element = ui.NewColumn(bodyID, child)
			if grid {
				body = ui.NewGrid(bodyID, 1, 1, ui.GridCell{Element: child}).FitContent()
			}
			nested := NewScrollView(ui.ID(id), body, DefaultStyle())
			nested.SetStyleClasses(id)
			views = append(views, nested)
			fmt.Fprintf(&css, ".%s { height: %dpx; }\n", id, 200-i*15)
			child = nested
		}
		Expect(newFileThemePaths(css.String(), "", "").load(views...)).Error().NotTo(HaveOccurred())
		Expect(child.Layout(nil, ui.Constraints{Max: ui.Size{Width: 600, Height: 250}})).Error().NotTo(HaveOccurred())
		Expect(doc.calls).To(BeNumerically(">", 0))
		Expect(doc.calls).To(BeNumerically("<=", limit))
	}, ginkgo.Entry("columns", false, 2), ginkgo.Entry("content grids add one track measurement", true, 3))
	ginkgo.It("excludes padding from the document and stops a drag after resize", func() {
		paths := newFileThemePaths("scroll-view {padding: 5px;}", "", "")
		Expect(paths.load(view)).Error().NotTo(HaveOccurred())
		Expect(view.Layout(nil, bounds)).Error().NotTo(HaveOccurred())
		Expect(view.CursorAt(ui.Point{X: 3, Y: 7})).To(Equal(ui.CursorDefault))
		Expect(view.CursorAt(ui.Point{X: 7, Y: 7})).To(Equal(ui.CursorText))
		Expect(doc.hit).To(Equal(ui.Point{X: 2, Y: 2}))
		Expect(router.Route(ui.Event{Target: view.ID(), Type: ui.EventPointerDown, Pointer: ui.Point{X: 85, Y: 10}})).To(BeTrue())
		Expect(editor.CapturedCursor(&router)).NotTo(BeZero())
		Expect(view.Layout(nil, ui.Constraints{Max: ui.Size{Width: 100, Height: 60}})).Error().NotTo(HaveOccurred())
		Expect(editor.CapturedCursor(&router)).To(BeZero())
	})
	ginkgo.DescribeTable("passes wheel input through a collection that fits its own bounds", func(tree bool) {
		var child ui.Element
		if tree {
			node := &TreeNode{ID: "root", Label: "Root"}
			for i := range 12 {
				node.Children = append(node.Children, &TreeNode{ID: ui.ID(fmt.Sprint(i)), Label: "row"})
			}
			state := NewTreeState()
			state.SetExpanded(node.ID, true)
			child = NewTree("tree", node, state, DefaultStyle(), nil)
		} else {
			child = NewList("list", make([]string, 12), NewListState(), DefaultStyle(), nil)
		}
		v := NewScrollView("viewport", child, DefaultStyle())
		Expect(router.Register(v)).To(Succeed())
		Expect(router.Register(child)).To(Succeed())
		Expect(v.Layout(nil, bounds)).Error().NotTo(HaveOccurred())
		Expect(router.Route(ui.Event{Type: ui.EventMouseWheel, Target: v.ID(), Pointer: ui.Point{X: 12, Y: 12}, Wheel: ui.Point{Y: -1}})).To(BeTrue())
		Expect(v.Offset().Y).To(BeNumerically(">", 0))
		Expect(router.Focus(child.ID())).To(Succeed())
		Expect(router.Route(ui.Event{Type: ui.EventKeyDown, Key: "PageDown"})).To(BeFalse())
	}, ginkgo.Entry("list", false), ginkgo.Entry("tree", true))
	ginkgo.It("invalidates a nested thumb when the outer document moves", func() {
		outer := NewScrollView("outer", view, view.defaultStyle)
		Expect(newFileThemePaths("scroll-view {height:150px;}", "", "").load(view)).Error().NotTo(HaveOccurred())
		Expect(router.Register(outer)).To(Succeed())
		Expect(outer.Layout(nil, bounds)).Error().NotTo(HaveOccurred())
		Expect(router.Route(ui.Event{Target: outer.ID(), Type: ui.EventPointerDown, Pointer: ui.Point{X: 76, Y: 4}})).To(BeTrue())
		Expect(editor.CapturedCursor(&router)).NotTo(BeZero())
		outer.SetOffset(ui.Point{Y: 30})
		Expect(editor.CapturedCursor(&router)).To(BeZero())
		Expect(router.Route(ui.Event{Target: outer.ID(), Type: ui.EventPointerUp, Pointer: ui.Point{X: 76, Y: 45}})).To(BeFalse())
		Expect(view.Offset()).To(BeZero())
	})
	ginkgo.It("hands a wheel event to the parent only at the inner limit", func() {
		outer := NewScrollView("outer", view, view.defaultStyle)
		paths := newFileThemePaths(`scroll-view {height: 150px;}`, "", "")
		Expect(paths.load(view)).Error().NotTo(HaveOccurred())
		Expect(router.Register(outer)).To(Succeed())
		Expect(outer.Layout(nil, bounds)).Error().NotTo(HaveOccurred())
		e := ui.Event{Type: ui.EventMouseWheel, Target: outer.ID(), Pointer: ui.Point{X: 5, Y: 5}, Wheel: ui.Point{Y: -1}}
		Expect(router.Route(e)).To(BeTrue())
		Expect(view.Offset().Y).To(BeNumerically(">", 0))
		Expect(outer.Offset()).To(BeZero())
		view.SetOffset(ui.Point{Y: 1000})
		Expect(router.Route(e)).To(BeTrue())
		Expect(outer.Offset().Y).To(BeNumerically(">", 0))
		outer.SetOffset(ui.Point{Y: 1000})
		Expect(router.Route(e)).To(BeFalse())
	})
})

func BenchmarkScrollViewWheel(b *testing.B) {
	v := NewScrollView("view", &scrollDocument{size: ui.Size{Width: 400, Height: 800}}, DefaultStyle())
	if _, err := v.Layout(nil, ui.Constraints{Max: ui.Size{Width: 300, Height: 300}}); err != nil {
		b.Fatal(err)
	}
	e := ui.Event{Type: ui.EventMouseWheel, Target: v.ID(), Pointer: ui.Point{X: 20, Y: 20}, Wheel: ui.Point{Y: 1}}
	b.ReportAllocs()
	for b.Loop() {
		e.Wheel.Y = -e.Wheel.Y
		if !v.HandleEvent(nil, e) {
			b.Fatal("no scroll")
		}
	}
}
