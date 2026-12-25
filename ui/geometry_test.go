package ui

import (
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

var _ = Describe("Geometry", func() {
	It("constrains a size to the supplied bounds", func() {
		constraints := Constraints{
			Min: Size{Width: 10, Height: 20},
			Max: Size{Width: 100, Height: 200},
		}
		size := (Size{Width: 5, Height: 250}).Constrain(constraints)
		Expect(size).To(Equal(Size{Width: 10, Height: 200}))
	})

	It("checks whether a rectangle contains a point", func() {
		rect := Rect{X: 10, Y: 20, Width: 30, Height: 40}
		Expect(rect.Contains(Point{X: 15, Y: 25})).To(BeTrue())
		Expect(rect.Contains(Point{X: 40, Y: 25})).To(BeFalse())
	})
})
