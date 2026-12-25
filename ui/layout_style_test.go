package ui

import (
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

type layoutStyleElement struct {
	id            ID
	state         StateMetadata
	layoutContext *LayoutContext
	events        []Event
}

func (e *layoutStyleElement) ID() ID { return e.id }
func (e *layoutStyleElement) Layout(context *LayoutContext, _ Constraints) (Size, error) {
	e.layoutContext = context
	return Size{Width: 10, Height: 10}, nil
}
func (e *layoutStyleElement) Paint(*PaintContext) {}
func (e *layoutStyleElement) HandleEvent(_ *EventContext, event Event) bool {
	e.events = append(e.events, event)
	return true
}
func (e *layoutStyleElement) StateMetadata() StateMetadata         { return e.state }
func (e *layoutStyleElement) SetStateMetadata(state StateMetadata) { e.state = state }

var _ = Describe("Nested layout and input routing", func() {
	It("forwards text measurement and shaping through nested containers", func() {
		child := &layoutStyleElement{id: ID("child")}
		row := NewRow(ID("row"), child)
		column := NewColumn(ID("column"), row)
		size := Size{Width: 42, Height: 17}
		geometry := TextGeometry{EndCaret: Rect{Height: 17}}
		context := &LayoutContext{
			Measure: func(string, string, float32) (Size, error) { return size, nil },
			Shape:   func(string, string, float32) (TextGeometry, error) { return geometry, nil },
		}

		_, err := column.Layout(context, Constraints{Max: Size{Width: 100, Height: 100}})
		Expect(err).NotTo(HaveOccurred())
		Expect(child.layoutContext.MeasureText("", "", 17)).To(Equal(size))
		Expect(child.layoutContext.ShapeText("", "", 17)).To(Equal(geometry))
	})

	It("routes nested events through disabled state suppression", func() {
		child := &layoutStyleElement{id: ID("child")}
		row := NewRow(ID("row"), child)
		router := Router{}
		Expect(router.Register(row)).To(Succeed())
		_, err := row.Layout(nil, Constraints{Max: Size{Width: 100, Height: 100}})
		Expect(err).NotTo(HaveOccurred())

		_, err = router.Route(Event{Type: EventPointerMove, Target: row.id, Pointer: Point{X: 5, Y: 5}})
		Expect(err).NotTo(HaveOccurred())
		Expect(child.state.Hover).To(BeTrue())
		Expect(router.Register(child)).To(Succeed())
		child.events = nil
		Expect(router.SetDisabled(child.id, true)).To(Succeed())
		handled, err := router.Route(Event{Type: EventPointerDown, Target: row.id, Pointer: Point{X: 5, Y: 5}})
		Expect(err).NotTo(HaveOccurred())
		Expect(handled).To(BeFalse())
		Expect(child.events).To(BeEmpty())
	})

	It("forwards focus and disabled metadata through spaced elements", func() {
		child := &layoutStyleElement{id: ID("child")}
		spaced := NewSpaced(child, Edges{}, Edges{})
		router := Router{}
		Expect(router.Register(spaced)).To(Succeed())
		Expect(router.Focus(child.id)).To(Succeed())
		Expect(child.state.Focus).To(BeTrue())
		Expect(router.SetDisabled(child.id, true)).To(Succeed())
		Expect(child.state.Disabled).To(BeTrue())
		Expect(child.state.Focus).To(BeFalse())
	})
})
