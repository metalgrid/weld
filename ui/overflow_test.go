package ui

import (
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

var _ = Describe("Container overflow", func() {
	It("preserves child sizes when a column overflows", func() {
		first := &fixedElement{id: ID("first"), size: Size{Width: 10, Height: 20}}
		second := &fixedElement{id: ID("second"), size: Size{Width: 20, Height: 10}}
		column := NewColumn(ID("column"), first, second)
		_, err := column.Layout(nil, Constraints{Max: Size{Width: 100, Height: 15}})
		Expect(err).NotTo(HaveOccurred())
		Expect(column.childRects[0].Height).To(Equal(float32(20)))
		Expect(column.childRects[1].Height).To(Equal(float32(10)))
	})
})
