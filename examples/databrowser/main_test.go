package main

import (
	"github.com/metalgrid/weld/ui"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

var _ = Describe("The stock browser", func() {
	It("lays out the local theme and exposes a jump to a distant asset without the desktop", func() {
		var focused ui.ID
		b := &stockBrowser{
			model: newStockModel(stockCount),
			focus: func(id ui.ID) error {
				focused = id
				return nil
			},
		}
		root, err := b.build("theme")
		Expect(err).NotTo(HaveOccurred())
		size := ui.Size{Width: 1000, Height: 660}
		constraints := ui.Constraints{Min: size, Max: size}
		_, err = root.Layout(nil, constraints)
		Expect(err).NotTo(HaveOccurred())
		Expect(b.status.Accessibility().Name).To(HavePrefix("Last action: Ready."))

		b.jump()
		Expect(focused).To(Equal(tableID))
		Expect(b.table.Selected().Row).To(Equal(findAsset))
		Expect(b.table.Selected().Column).To(BeEmpty())
		Expect(b.status.Accessibility().Name).To(Equal("Last action: Asset found."))

		_, err = root.Layout(nil, constraints)
		Expect(err).NotTo(HaveOccurred())
		paint := ui.NewPaintContext(ui.Point{})
		root.Paint(paint)
		Expect(paint.Commands()).To(ContainElement(HaveField("Text", string(findAsset))))
		Expect(paint.Commands()).To(ContainElement(HaveField("Text", HavePrefix("Last action  /  Found WS-100000"))))
		b.selectCell(b.table.Selected())
		Expect(b.status.Accessibility().Name).To(Equal("Last action: Row selected."))
		cell := b.table.Selected()
		cell.Column = targetColumn
		Expect(b.commit(cell, "4025")).To(Succeed())
		Expect(b.status.Accessibility().Name).To(Equal("Last action: Edit saved."))
	})
})
