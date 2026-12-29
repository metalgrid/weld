package ui

import (
	"github.com/metalgrid/weld/internal/viewport"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

var _ = Describe("Container reveal placement", func() {
	It("uses the same child-local origin as paint in plain and styled containers", func() {
		first := &placementProbe{id: "first", intrinsic: Size{Width: 10, Height: 6}}
		target := &placementProbe{id: "target", intrinsic: Size{Width: 12, Height: 8}, draw: Rect{Width: 12, Height: 8}}
		plain := NewRow("plain", first, target)
		styled := newStyledContainer("styled", LayoutRow, compileSizing("padding: 3px; gap: 5px;"),
			styledChild{element: first}, styledChild{element: target, style: compileSizing("margin: 2px;")})
		for _, c := range []*Container{plain, styled} {
			Expect(c.Layout(&LayoutContext{}, Constraints{Max: Size{Width: 100, Height: 100}})).Error().NotTo(HaveOccurred())
			paint := NewPaintContext(Point{})
			c.Paint(paint)
			Expect(paint.Commands()).To(HaveLen(2))
			placed := paint.Commands()[1].Rect
			Expect(viewport.Reveal(c, "target", Rect{})).To(Equal(placed))
			Expect(viewport.Reveal(c, "target", Rect{X: 1, Y: 2, Width: 3, Height: 4})).
				To(Equal(Rect{X: placed.X + 1, Y: placed.Y + 2, Width: 3, Height: 4}))
			Expect(viewport.Reveal(c, "missing", Rect{})).To(BeZero())
		}
	})
})
