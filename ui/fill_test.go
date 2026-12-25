package ui

import (
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

var _ = Describe("Fill grid", func() {
	It("uses exact track bounds", func() {
		first := &fixedElement{id: ID("first"), size: Size{Width: 10, Height: 10}}
		second := &fixedElement{id: ID("second"), size: Size{Width: 20, Height: 20}}
		grid := NewGrid(ID("grid"), 1, 2,
			GridCell{Element: first, Row: 0, Column: 0},
			GridCell{Element: second, Row: 0, Column: 1},
		)
		_, err := grid.Layout(nil, Constraints{Max: Size{Width: 200, Height: 100}})
		Expect(err).NotTo(HaveOccurred())
		Expect(grid.childRects[0].Width).To(Equal(float32(100)))
		Expect(grid.childRects[0].Height).To(Equal(float32(100)))
		Expect(grid.childRects[1].Width).To(Equal(float32(100)))
		Expect(grid.childRects[1].Height).To(Equal(float32(100)))
	})
})
