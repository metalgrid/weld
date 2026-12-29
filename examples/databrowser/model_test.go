package main

import (
	"testing"

	"github.com/metalgrid/weld/ui"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

func TestStockModel(t *testing.T) {
	RegisterFailHandler(Fail)
	RunSpecs(t, "Data browser suite")
}

var _ = Describe("The stock model", func() {
	It("generates 100,000 distinct asset IDs with duplicate values and long notes", func() {
		m := newStockModel(stockCount)
		Expect(m.RowCount()).To(Equal(100_000))
		Expect(m.RowID(0)).To(Equal(ui.ID("WS-000001")))
		Expect(m.RowID(stockCount - 1)).To(Equal(ui.ID("WS-100000")))
		for i := range m.RowCount() {
			id := m.RowID(i)
			if index, ok := m.IndexOf(id); !ok || index != i {
				Fail("asset ID does not round trip: " + string(id))
			}
		}
		Expect(m.CellText(0, 1)).To(Equal(m.CellText(12, 1)))
		Expect(m.CellText(0, 4)).To(ContainSubstring("cross-check the receiving manifest"))
	})

	It("includes locked rows but refuses to enable them or missing IDs", func() {
		m := newStockModel(10)
		Expect(m.RowID(6)).To(Equal(ui.ID("WS-000007")))
		Expect(m.CellText(6, 2)).To(Equal("Locked"))
		Expect(m.enabled("WS-000007")).To(BeFalse())
		Expect(m.enabled("WS-999999")).To(BeFalse())
		Expect(m.enabled("WS-000001")).To(BeTrue())
	})

	It("sorts duplicate values by original ID in either direction and rebuilds the inverse lookup", func() {
		m := newStockModel(13)
		Expect(m.sortBy(assetColumn, true)).To(Succeed())
		Expect(m.RowID(0)).To(Equal(ui.ID("WS-000013")))

		Expect(m.sortBy(areaColumn, false)).To(Succeed())
		Expect(m.RowID(0)).To(Equal(ui.ID("WS-000005")))
		Expect(m.RowID(1)).To(Equal(ui.ID("WS-000011")))
		index, found := m.IndexOf("WS-000011")
		Expect(found).To(BeTrue())
		Expect(index).To(Equal(1))

		Expect(m.sortBy(areaColumn, true)).To(Succeed())
		Expect(m.RowID(0)).To(Equal(ui.ID("WS-000004")))
		Expect(m.RowID(1)).To(Equal(ui.ID("WS-000010")))
		index, found = m.IndexOf("WS-000011")
		Expect(found).To(BeTrue())
		Expect(m.RowID(index)).To(Equal(ui.ID("WS-000011")))
		Expect(m.sortBy(stateColumn, false)).To(Succeed())
		Expect(m.RowID(0)).To(Equal(ui.ID("WS-000003")))
	})

	It("rejects an unsupported sort without changing order", func() {
		m := newStockModel(2)
		Expect(m.sortBy(noteColumn, true)).To(MatchError(ContainSubstring("is not sortable")))
		Expect(m.RowID(0)).To(Equal(ui.ID("WS-000001")))
	})

	It("updates only the addressed asset after sorting and accepts the target limits", func() {
		m := newStockModel(10)
		Expect(m.sortBy(assetColumn, true)).To(Succeed())
		_, err := m.commitTarget("WS-000001", " 5000 ")
		Expect(err).NotTo(HaveOccurred())
		Expect(m.CellText(9, 3)).To(Equal("5000"))
		Expect(m.CellText(0, 3)).To(Equal("358"))
		_, err = m.commitTarget("WS-000001", "1")
		Expect(err).NotTo(HaveOccurred())
		Expect(m.CellText(9, 3)).To(Equal("1"))
	})

	DescribeTable("rejects invalid targets without overwriting the old value", func(text string) {
		m := newStockModel(1)
		_, err := m.commitTarget("WS-000001", text)
		Expect(err).To(MatchError(ContainSubstring("whole number from 1 to 5000")))
		Expect(m.CellText(0, 3)).To(Equal("25"))
	},
		Entry("blank", " "),
		Entry("fractional", "2.5"),
		Entry("too low", "0"),
		Entry("too high", "5001"),
		Entry("overflowing an integer", "9000000000000000000000000000"),
	)

	It("rejects missing and locked assets without applying an edit", func() {
		m := newStockModel(8)
		_, err := m.commitTarget("WS-999999", "30")
		Expect(err).To(MatchError(ContainSubstring("unknown asset")))
		_, err = m.commitTarget("WS-000007", "30")
		Expect(err).To(MatchError(ContainSubstring("is locked for audit")))
		Expect(m.CellText(6, 3)).To(Equal("247"))
	})
})
