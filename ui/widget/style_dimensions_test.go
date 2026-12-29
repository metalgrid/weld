package widget

import (
	"github.com/metalgrid/weld/ui"
	ginkgo "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	"math"
)

var _ = ginkgo.Describe("Typed style dimensions", func() {
	ginkgo.It("rejects non-finite dimensions before changing scroll state", func() {
		constraints := ui.Constraints{Max: ui.Size{Width: 200, Height: 20}}
		for _, n := range []float32{float32(math.NaN()), float32(math.Inf(1)), float32(math.Inf(-1))} {
			s := DefaultStyle()
			for _, field := range []*float32{&s.Padding, &s.FontSize, &s.IndicatorSize, &s.ItemGap, &s.Margin.Left} {
				original := *field
				*field = n
				bad := s
				*field = original
				state := NewListState()
				state.SetContentSize(100)
				state.SetViewportSize(20)
				state.SetOffset(30)
				list := NewList("list", []string{"one"}, state, bad, nil)
				Expect(list.Layout(nil, constraints)).Error().To(HaveOccurred())
				Expect(list.LayoutResolved(nil, constraints, bad)).Error().To(HaveOccurred())
				Expect(state.Offset()).To(Equal(float32(30)))
				_, err := list.LayoutResolved(nil, constraints, s)
				Expect(err).NotTo(HaveOccurred())
			}
		}
	})
})
