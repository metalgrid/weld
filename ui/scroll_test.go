package ui

import (
	"math"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

var _ = Describe("ScrollState", func() {
	It("clamps offsets to the scrollable range", func() {
		state := NewScrollState()
		state.SetContentSize(100)
		state.SetViewportSize(40)
		state.SetOffset(90)
		Expect(state.Offset()).To(Equal(float32(60)))

		state.ScrollBy(-100)
		Expect(state.Offset()).To(Equal(float32(0)))
		state.ScrollBy(20)
		Expect(state.Offset()).To(Equal(float32(20)))
	})

	It("keeps the previous bounds and offset on invalid input and recovers", func() {
		s := NewScrollState()
		s.SetContentSize(60)
		s.SetViewportSize(20)
		nan := float32(math.NaN())
		s.SetOffset(nan)
		s.ScrollBy(20)
		Expect(s.Offset()).To(Equal(float32(20)))
		s.ScrollBy(nan)
		for _, n := range []float32{nan, float32(math.Inf(-1)), float32(math.Inf(1))} {
			s.SetContentSize(n)
			s.SetViewportSize(n)
			Expect(s.Offset()).To(Equal(float32(20)))
			first, last := s.VisibleRange([]float32{0, 20, 40, 60})
			Expect(first).To(Equal(1))
			Expect(last).To(Equal(2))
		}
		s.ScrollBy(float32(math.Inf(1)))
		Expect(s.Offset()).To(Equal(float32(40)))
		s.SetContentSize(30)
		Expect(s.Offset()).To(Equal(float32(10)))
		s.SetOffset(float32(math.Inf(-1)))
		Expect(s.Offset()).To(BeZero())
		s.SetContentSize(0)
		s.ScrollBy(20)
		Expect(s.Offset()).To(BeZero())
	})
	It("finds the visible row range", func() {
		state := NewScrollState()
		state.SetContentSize(100)
		state.SetViewportSize(40)
		state.SetOffset(20)
		first, last := state.VisibleRange([]float32{8, 28, 48, 68})
		Expect(first).To(Equal(0))
		Expect(last).To(Equal(3))
	})
})
