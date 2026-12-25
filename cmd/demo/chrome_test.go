package main

import (
	"github.com/metalgrid/weld/ui"
	"github.com/metalgrid/weld/ui/widget"
	ginkgo "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

var _ = ginkgo.Describe("demo chrome", func() {
	ginkgo.DescribeTable("keeps every tab label visible",
		func(size ui.Size) {
			d := &demo{}
			style := widget.DefaultStyle()
			tabs := widget.NewTabs(ui.ID("tabs"), []widget.TabItem{
				{ID: ui.ID("buttons"), Label: "Buttons"},
				{ID: ui.ID("collections"), Label: "Collections"},
				{ID: ui.ID("inputs"), Label: "Inputs"},
				{ID: ui.ID("typography"), Label: "Typography"},
				{ID: ui.ID("dropdowns"), Label: "Dropdowns"},
				{ID: ui.ID("gallery"), Label: "Gallery"},
			}, widget.NewTabState(), style, nil)
			d.chromePanel(tabs, style)
			_, err := d.shell.Layout(nil, ui.Constraints{Min: size, Max: size})
			Expect(err).NotTo(HaveOccurred())
			paint := ui.NewPaintContext(ui.Point{})
			d.shell.Paint(paint)
			text := make(map[string]bool)
			for _, command := range paint.Commands() {
				if command.Type == ui.PaintText {
					text[command.Text] = true
				}
			}
			for _, label := range []string{"Buttons", "Collections", "Inputs", "Typography", "Dropdowns", "Gallery"} {
				Expect(text).To(HaveKey(label))
			}
		},
		ginkgo.Entry("at 640 by 480", ui.Size{Width: 640, Height: 480}),
		ginkgo.Entry("at 1024 by 720", ui.Size{Width: 1024, Height: 720}),
	)
})
