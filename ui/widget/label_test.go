package widget

import (
	"github.com/metalgrid/weld/ui"
	ginkgo "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

var _ = ginkgo.Describe("Label", func() {
	ginkgo.It("measures and paints its text", func() {
		label := NewLabel(ui.ID("label"), "Hello", DefaultStyle())
		size, err := label.Layout(nil, ui.Constraints{Max: ui.Size{Width: 500, Height: 100}})
		Expect(err).NotTo(HaveOccurred())
		Expect(size.Width).To(BeNumerically(">", 0))
		Expect(size.Height).To(BeNumerically(">", 0))

		context := ui.NewPaintContext(ui.Point{})
		label.Paint(context)
		commands := context.Commands()
		Expect(commands).To(HaveLen(1))
		Expect(commands[0].Type).To(Equal(ui.PaintText))
		Expect(commands[0].Text).To(Equal("Hello"))
	})
})
