package ui

import (
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

type sizingProbeElement struct {
	id          ID
	size        Size
	constraints []Constraints
	events      []Event
}

func (e *sizingProbeElement) ID() ID { return e.id }

func (e *sizingProbeElement) Layout(_ *LayoutContext, constraints Constraints) (Size, error) {
	e.constraints = append(e.constraints, constraints)
	return e.size, nil
}

func (e *sizingProbeElement) Paint(context *PaintContext) {
	context.Add(PaintCommand{Type: PaintRect, Rect: Rect{Width: e.size.Width, Height: e.size.Height}})
}

func (e *sizingProbeElement) HandleEvent(_ *EventContext, event Event) bool {
	e.events = append(e.events, event)
	return true
}

var _ = Describe("Sizing and placement baseline", func() {
	It("applies minimum and maximum constraints without rejecting inverted bounds", func() {
		constraints := Constraints{
			Min: Size{Width: 20, Height: 30},
			Max: Size{Width: 10, Height: 40},
		}

		Expect((Size{Width: 15, Height: 35}).Constrain(constraints)).To(Equal(Size{Width: 10, Height: 35}))
	})

	It("propagates a zero maximum to the child and clamps the returned size", func() {
		child := &sizingProbeElement{id: ID("child"), size: Size{Width: 20, Height: 30}}
		row := NewRow(ID("row"), child)

		size, err := row.Layout(nil, Constraints{Max: Size{Width: 0, Height: 100}})
		Expect(err).NotTo(HaveOccurred())

		Expect(size.Width).To(BeZero())
		Expect(child.constraints).To(HaveLen(1))
		Expect(child.constraints[0].Max.Width).To(BeZero())
		Expect(child.constraints[0].Max.Height).To(Equal(float32(100)))
	})

	It("reports zero and tiny viewport sizes with constraint-ignoring probe rectangles", func() {
		child := &sizingProbeElement{id: ID("child"), size: Size{Width: 20, Height: 30}}
		row := NewRow(ID("row"), child)

		size, err := row.Layout(nil, Constraints{})
		Expect(err).NotTo(HaveOccurred())
		Expect(size).To(Equal(Size{}))
		Expect(row.childRects[0]).To(Equal(Rect{Width: 20, Height: 30}))

		size, err = row.Layout(nil, Constraints{Max: Size{Width: 5, Height: 1}})
		Expect(err).NotTo(HaveOccurred())
		Expect(size).To(Equal(Size{Width: 5, Height: 1}))
		Expect(row.childRects[0]).To(Equal(Rect{Width: 20, Height: 30}))
	})

	It("applies each wrapper inset once to its child constraints", func() {
		child := &sizingProbeElement{id: ID("child"), size: Size{Width: 20, Height: 30}}
		inner := NewSpaced(child,
			Edges{Top: 1, Right: 2, Bottom: 3, Left: 4},
			Edges{Top: 5, Right: 6, Bottom: 7, Left: 8},
		)
		outer := NewSpaced(inner,
			Edges{Top: 9, Right: 10, Bottom: 11, Left: 12},
			Edges{Top: 13, Right: 14, Bottom: 15, Left: 16},
		)

		size, err := outer.Layout(nil, Constraints{
			Min: Size{Width: 100, Height: 100},
			Max: Size{Width: 200, Height: 200},
		})
		Expect(err).NotTo(HaveOccurred())

		Expect(size).To(Equal(Size{Width: 100, Height: 100}))
		Expect(child.constraints).To(HaveLen(1))
		Expect(child.constraints[0].Min).To(Equal(Size{Width: 28, Height: 36}))
		Expect(child.constraints[0].Max).To(Equal(Size{Width: 128, Height: 136}))
	})

	It("produces an empty clip for disjoint paint rectangles", func() {
		parent := NewPaintContext(Point{X: 10, Y: 20})
		parent.SetClip(Rect{Width: 30, Height: 40})
		child := parent.Child(Point{X: 50, Y: 60})
		child.SetClip(Rect{Width: 20, Height: 20})
		child.Add(PaintCommand{Type: PaintRect, Rect: Rect{Width: 10, Height: 10}})

		commands := child.Commands()
		Expect(commands).To(HaveLen(1))
		Expect(commands[0].Clip).NotTo(BeNil())
		Expect(commands[0].Clip.Width).To(BeZero())
		Expect(commands[0].Clip.Height).To(BeZero())
	})

	It("keeps layout and hit rectangles at the same clipped child edges", func() {
		child := &sizingProbeElement{id: ID("child"), size: Size{Width: 20, Height: 30}}
		row := NewRow(ID("row"), child)
		size, err := row.Layout(nil, Constraints{Max: Size{Width: 10, Height: 10}})
		Expect(err).NotTo(HaveOccurred())
		Expect(size).To(Equal(Size{Width: 10, Height: 10}))

		paint := NewPaintContext(Point{})
		row.Paint(paint)
		commands := paint.Commands()
		Expect(commands).To(HaveLen(1))
		Expect(commands[0].Clip).NotTo(BeNil())
		Expect(*commands[0].Clip).To(Equal(Rect{Width: 10, Height: 10}))

		handled := row.HandleEvent(&EventContext{}, Event{
			Type: EventPointerDown, Target: row.ID(), Pointer: Point{X: 9, Y: 9},
		})
		Expect(handled).To(BeTrue())
		Expect(child.events).To(HaveLen(1))

		child.events = nil
		handled = row.HandleEvent(&EventContext{}, Event{
			Type: EventPointerDown, Target: row.ID(), Pointer: Point{X: 10, Y: 9},
		})
		Expect(handled).To(BeFalse())
		Expect(child.events).To(BeEmpty())

		handled = row.HandleEvent(&EventContext{}, Event{
			Type: EventPointerDown, Target: row.ID(), Pointer: Point{X: 9, Y: 10},
		})
		Expect(handled).To(BeFalse())
		Expect(child.events).To(BeEmpty())
	})
})
