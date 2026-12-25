package ui

import (
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

var _ = Describe("Container layout contexts", func() {
	It("passes shaping through rows and grids", func() {
		child := &placementProbe{id: "child", intrinsic: Size{Width: 10, Height: 10}}
		row := NewRow("row", child)
		grid := NewGrid("grid", 1, 1, GridCell{Element: row})
		want := TextGeometry{EndCaret: Rect{Height: 17}}
		parent := &LayoutContext{Shape: func(string, string, float32) (TextGeometry, error) {
			return want, nil
		}}

		_, err := grid.Layout(parent, Constraints{Max: Size{Width: 100, Height: 100}})
		Expect(err).NotTo(HaveOccurred())
		Expect(child.layoutContext.ShapeText("", "", 17)).To(Equal(want))
	})
})
