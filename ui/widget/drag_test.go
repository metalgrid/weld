package widget

import (
	"errors"
	"reflect"

	"github.com/metalgrid/weld/internal/drag"
	"github.com/metalgrid/weld/internal/editor"
	"github.com/metalgrid/weld/internal/viewport"
	"github.com/metalgrid/weld/ui"
	ginkgo "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

type dragWrapper interface {
	ui.Element
	ui.InputChildrenProvider
	ui.CursorProvider
}

type dragLayoutProbe struct {
	*overlayProbe
	ctx *ui.LayoutContext
	err error
}

func (p *dragLayoutProbe) Layout(ctx *ui.LayoutContext, _ ui.Constraints) (ui.Size, error) {
	p.ctx = ctx
	return p.size, p.err
}

var _ = ginkgo.Describe("Drag wrappers", func() {
	ginkgo.DescribeTable("preserves the retained child's layout and routing", func(wrap func(ui.ID, ui.Element) dragWrapper) {
		child := &dragLayoutProbe{overlayProbe: &overlayProbe{id: "child", size: ui.Size{Width: 40, Height: 25}}}
		wrapper := wrap("wrapper", child)
		Expect(wrapper.ID()).To(Equal(ui.ID("wrapper")))

		measured := ui.Size{Width: 6, Height: 8}
		ctx := &ui.LayoutContext{
			Children: []ui.Element{wrapper},
			Measure:  func(string, string, float32) (ui.Size, error) { return measured, nil },
		}
		allocation := ui.Size{Width: 30, Height: 20}
		Expect(wrapper.Layout(ctx, ui.Constraints{Max: allocation})).To(Equal(allocation))
		Expect(child.ctx).NotTo(BeIdenticalTo(ctx))
		Expect(child.ctx.Children).To(BeNil())
		Expect(child.ctx.MeasureText("text", "", 12)).To(Equal(measured))
		Expect(ctx.Children).To(HaveLen(1))

		bounds := ui.Rect{Width: allocation.Width, Height: allocation.Height}
		Expect(viewport.Reveal(wrapper, string(child.ID()), ui.Rect{})).To(Equal(bounds))
		local := ui.Rect{X: 2, Y: 3, Width: 4, Height: 5}
		Expect(viewport.Reveal(wrapper, string(child.ID()), local)).To(Equal(local))
		Expect(viewport.Reveal(wrapper, "other", local)).To(BeZero())

		origin := ui.Point{X: 7, Y: 9}
		paint := ui.NewPaintContext(origin)
		wrapper.Paint(paint)
		Expect(paint.Commands()).To(HaveLen(1))
		Expect(paint.Commands()[0].Clip).To(HaveValue(Equal(ui.Rect{X: 7, Y: 9, Width: 30, Height: 20})))

		var router ui.Router
		Expect(router.Register(wrapper)).To(Succeed())
		var children []ui.Element
		wrapper.InputChildren(func(element ui.Element, visible bool) bool {
			Expect(visible).To(BeTrue())
			Expect(router.Register(element)).To(Succeed())
			children = append(children, element)
			return false
		})
		Expect(children).To(ConsistOf(BeIdenticalTo(child)))
		at := ui.Point{X: 3.25, Y: 4.5}
		outside := ui.Point{X: allocation.Width, Y: at.Y}
		hit, point := viewport.Hit[ui.Rect](ui.Element(wrapper), at)
		Expect(hit).To(BeIdenticalTo(child))
		Expect(point).To(Equal(at))
		hit, _ = viewport.Hit[ui.Rect](ui.Element(wrapper), outside)
		Expect(hit).To(BeNil())
		Expect(wrapper.CursorAt(at)).To(Equal(ui.CursorText))
		Expect(child.cursor).To(Equal(at))
		Expect(wrapper.CursorAt(outside)).To(Equal(ui.CursorDefault))
		Expect(overlayRoute(&router, wrapper.ID(), ui.EventPointerMove, outside)).To(BeFalse())
		Expect(child.events).To(BeEmpty())
		for _, kind := range []ui.EventType{ui.EventPointerMove, ui.EventMouseWheel, ui.EventPointerDown, ui.EventPointerUp} {
			Expect(overlayRoute(&router, wrapper.ID(), kind, at)).To(BeTrue())
			Expect(child.events[len(child.events)-1]).To(Equal(ui.Event{Target: child.ID(), Type: kind, Pointer: at}))
		}
		Expect(overlayRoute(&router, wrapper.ID(), ui.EventKeyDown, at)).To(BeFalse())
		Expect(router.Focus(child.ID())).To(Succeed())
		for _, kind := range []ui.EventType{ui.EventKeyDown, ui.EventTextInput} {
			Expect(overlayRoute(&router, "", kind, at)).To(BeTrue())
			Expect(child.events[len(child.events)-1]).To(Equal(ui.Event{Target: child.ID(), Type: kind, Pointer: at}))
		}
	}, ginkgo.Entry("source", func(id ui.ID, child ui.Element) dragWrapper {
		return NewDragSource(id, child, DragOptions{})
	}), ginkgo.Entry("target", func(id ui.ID, child ui.Element) dragWrapper {
		return NewDropTarget(id, child, DropOptions{})
	}))

	ginkgo.It("reports missing children and preserves the cause of failed child layout", func() {
		_, err := NewDragSource("source", nil, DragOptions{}).Layout(nil, ui.Constraints{})
		Expect(err).To(MatchError("widget: drag wrapper requires a child"))
		cause := errors.New("layout failure")
		child := &dragLayoutProbe{overlayProbe: &overlayProbe{id: "child"}, err: cause}
		_, err = NewDropTarget("target", child, DropOptions{}).Layout(nil, ui.Constraints{})
		Expect(err).To(MatchError(cause))
		Expect(err.Error()).To(ContainSubstring(`layout drag wrapper child "child"`))
	})

	ginkgo.It("keeps the innermost context anchor visible to both paint and secondary presses", func() {
		child := &overlayProbe{id: "child", size: ui.Size{Width: 30, Height: 20}}
		inner := NewAnchor("inner", child)
		target := NewDropTarget("target", inner, DropOptions{})
		source := NewDragSource("source", target, DragOptions{})
		outer := NewAnchor("outer", source)
		menu := &overlayProbe{id: "menu", size: ui.Size{Width: 10, Height: 8}}
		host := NewOverlayHost("host", outer, Overlay{ID: "inner-menu", Anchor: inner, Content: menu, Context: true})
		overlayLayout(host, 50, 40)
		overlayPaint(host, ui.Point{})
		Expect(host.contextBounds).To(Equal([]ui.Rect{{Width: 50, Height: 40}}))

		var router ui.Router
		for _, element := range []ui.Element{host, outer, source, target, inner, child, menu} {
			Expect(router.Register(element)).To(Succeed())
		}
		var anchors []string
		at := ui.Point{X: 3, Y: 4}
		editor.SetContextPress(&router, &editor.ContextPress{Open: func(id string) bool {
			anchors = append(anchors, id)
			return host.openContext(at.X, at.Y, true, func(candidate string) int {
				if candidate == id {
					return 0
				}
				return -1
			})
		}})
		Expect(overlayRoute(&router, host.ID(), ui.EventPointerDown, at)).To(BeTrue())
		Expect(anchors).To(Equal([]string{"inner"}))
		Expect(host.top()).NotTo(BeNil())
		Expect(child.events).To(BeEmpty())
	})

	ginkgo.It("seals callbacks and the byte limit behind the internal drag slot", func() {
		at := ui.Point{X: 2, Y: 3}
		result := ui.DragResult{Action: ui.DragMove, Status: ui.DragCompleted}
		var ended ui.DragResult
		source := NewDragSource("source", nil, DragOptions{
			Begin: func(point ui.Point) (ui.DragData, bool) { return ui.DragData{Value: point}, true },
			End:   func(r ui.DragResult) { ended = r },
		})
		choice := ui.DropChoice{Action: ui.DragCopy, Format: ui.DropText}
		var feedback ui.DropChoice
		var received ui.Drop
		target := NewDropTarget("target", nil, DropOptions{
			Accept: func(_ ui.DragOffer, point ui.Point) ui.DropChoice {
				Expect(point).To(Equal(at))
				return choice
			},
			Feedback: func(_ ui.Point, c ui.DropChoice) { feedback = c },
			Drop:     func(d ui.Drop) error { received = d; return nil },
			MaxBytes: 123,
		})
		for _, wrapper := range []ui.Element{source, target} {
			for _, field := range reflect.VisibleFields(reflect.TypeOf(wrapper).Elem()) {
				Expect(field.IsExported()).To(BeFalse(), "public field %s on %T", field.Name, wrapper)
			}
		}
		src, dst := drag.Of(source), drag.Of(target)
		Expect(src).NotTo(BeNil())
		Expect(dst).NotTo(BeNil())
		data, ok := src.Begin(at)
		Expect(ok).To(BeTrue())
		Expect(data.Value).To(Equal(at))
		src.End(result)
		Expect(ended).To(Equal(result))
		Expect(src.Accept).To(BeNil())
		Expect(dst.Begin).To(BeNil())
		Expect(dst.MaxBytes).To(Equal(int64(123)))
		Expect(dst.Accept(ui.DragOffer{}, at)).To(Equal(choice))
		dst.Feedback(at, choice)
		Expect(feedback).To(Equal(choice))
		drop := ui.Drop{At: at, Choice: choice, Text: "text"}
		Expect(dst.Drop(drop)).To(Succeed())
		Expect(received).To(Equal(drop))
	})
})
