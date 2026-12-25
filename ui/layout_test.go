package ui

import (
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

type fixedElement struct {
	id    ID
	size  Size
	color Color
}

func (e *fixedElement) ID() ID {
	return e.id
}

func (e *fixedElement) Layout(*LayoutContext, Constraints) (Size, error) {
	return e.size, nil
}

func (e *fixedElement) Paint(context *PaintContext) {
	context.Add(PaintCommand{
		Type:  PaintRect,
		Rect:  Rect{Width: e.size.Width, Height: e.size.Height},
		Color: e.color,
	})
}

func (e *fixedElement) HandleEvent(*EventContext, Event) bool {
	return false
}

type recordingFixedElement struct {
	fixedElement
	events []Event
}

func (e *recordingFixedElement) HandleEvent(_ *EventContext, event Event) bool {
	e.events = append(e.events, event)
	return true
}

var _ = Describe("Container layout", func() {
	It("visits direct input children in layout order through a spacing wrapper", func() {
		branch := NewColumn("branch", &fixedElement{id: "grandchild"})
		leaf := &fixedElement{id: "leaf"}
		root := NewSpaced(NewRow("root", branch, leaf), Edges{}, Edges{})
		var visited []Element
		root.InputChildren(func(child Element, visible bool) bool {
			Expect(visible).To(BeTrue())
			visited = append(visited, child)
			return true
		})
		Expect(visited).To(Equal([]Element{branch, leaf}))
	})
	It("lays out and paints a row in child order", func() {
		first := &fixedElement{id: ID("first"), size: Size{Width: 10, Height: 20}}
		second := &fixedElement{id: ID("second"), size: Size{Width: 30, Height: 40}}
		row := NewRow(ID("row"), first, second)

		size, err := row.Layout(nil, Constraints{Max: Size{Width: 100, Height: 100}})
		Expect(err).NotTo(HaveOccurred())
		Expect(size).To(Equal(Size{Width: 40, Height: 40}))

		context := NewPaintContext(Point{})
		row.Paint(context)
		commands := context.Commands()
		Expect(commands).To(HaveLen(2))
		Expect(commands[0].Rect.X).To(Equal(float32(0)))
		Expect(commands[1].Rect.X).To(Equal(float32(10)))
	})

	It("lays out a column", func() {
		first := &fixedElement{id: ID("first"), size: Size{Width: 10, Height: 20}}
		second := &fixedElement{id: ID("second"), size: Size{Width: 30, Height: 40}}
		column := NewColumn(ID("column"), first, second)

		size, err := column.Layout(nil, Constraints{Max: Size{Width: 100, Height: 100}})
		Expect(err).NotTo(HaveOccurred())
		Expect(size).To(Equal(Size{Width: 30, Height: 60}))
	})

	It("lays out a stack using the largest child", func() {
		first := &fixedElement{id: ID("first"), size: Size{Width: 10, Height: 20}}
		second := &fixedElement{id: ID("second"), size: Size{Width: 30, Height: 40}}
		stack := NewStack(ID("stack"), first, second)

		size, err := stack.Layout(nil, Constraints{Max: Size{Width: 100, Height: 100}})
		Expect(err).NotTo(HaveOccurred())
		Expect(size).To(Equal(Size{Width: 30, Height: 40}))
	})

	It("routes pointer events in child-local coordinates", func() {
		child := &recordingFixedElement{}
		child.id = ID("target")
		child.size = Size{Width: 20, Height: 50}
		spacer := &fixedElement{id: ID("spacer"), size: Size{Width: 10, Height: 50}}
		row := NewRow(ID("row"), spacer, child)
		_, err := row.Layout(nil, Constraints{Max: Size{Width: 200, Height: 200}})
		Expect(err).NotTo(HaveOccurred())

		handled := row.HandleEvent(&EventContext{}, Event{
			Type:    EventPointerDown,
			Target:  row.ID(),
			Pointer: Point{X: 25, Y: 5},
		})
		Expect(handled).To(BeTrue())
		Expect(child.events).To(HaveLen(1))
		Expect(child.events[0].Pointer.X).To(Equal(float32(15)))
	})
})
