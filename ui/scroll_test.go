package ui

import (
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
