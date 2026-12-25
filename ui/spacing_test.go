package ui

import (
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

var _ = Describe("Spaced", func() {
	It("applies padding and margin around an element", func() {
		element := &fixedElement{id: ID("element"), size: Size{Width: 10, Height: 20}}
		spaced := NewSpaced(element,
			Edges{Top: 1, Right: 2, Bottom: 3, Left: 4},
			Edges{Top: 5, Right: 6, Bottom: 7, Left: 8},
		)
		size, err := spaced.Layout(nil, Constraints{Max: Size{Width: 100, Height: 100}})
		Expect(err).NotTo(HaveOccurred())
		Expect(size).To(Equal(Size{Width: 30, Height: 36}))

		context := NewPaintContext(Point{})
		spaced.Paint(context)
		commands := context.Commands()
		Expect(commands).To(HaveLen(1))
		Expect(commands[0].Rect.X).To(Equal(float32(12)))
		Expect(commands[0].Rect.Y).To(Equal(float32(6)))
	})
})
