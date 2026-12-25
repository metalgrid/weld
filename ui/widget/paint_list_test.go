package widget

import (
	"github.com/metalgrid/weld/ui"
	ginkgo "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

var _ = ginkgo.Describe("List and dropdown visual paint paths", func() {
	ginkgo.It("uses themed commands for list rows and dropdown rows", func() {
		style := DefaultStyle()
		style.BorderRadius = 8

		listState := NewListState()
		listState.Select(0)
		list := NewList(ui.ID("list"), []string{"One", "Two"}, listState, style, nil)
		Expect(countPaintCommands(paintCommandsForWidget(list), ui.PaintRoundedRect)).To(Equal(2))

		dropdownState := NewDropdownState()
		dropdownState.SetOpen(true)
		dropdownState.setActive(0)
		dropdown := NewDropdown(ui.ID("dropdown"), []string{"One", "Two"}, dropdownState, style, nil)
		Expect(countPaintCommands(paintCommandsForWidget(dropdown), ui.PaintRoundedRect)).To(Equal(2))
	})

	ginkgo.It("invalidates cached list measurements when the file palette changes the font size", func() {
		style := DefaultStyle()
		style.Padding = 0
		calls := 0
		context := &ui.LayoutContext{Measure: func(text, fontPath string, fontSize float32) (ui.Size, error) {
			calls++
			return ui.Size{Width: 20, Height: 10}, nil
		}}
		list := NewList(ui.ID("list"), []string{"One"}, NewListState(), style, nil)
		constraints := ui.Constraints{Max: ui.Size{Width: 500, Height: 200}}
		_, err := list.Layout(context, constraints)
		Expect(err).NotTo(HaveOccurred())
		firstCalls := calls
		_, err = list.Layout(context, constraints)
		Expect(err).NotTo(HaveOccurred())
		Expect(calls).To(Equal(firstCalls))

		paths := newFileThemePaths("", "", `list { font-size: 30px; }`)
		theme, err := paths.load(list)
		Expect(err).NotTo(HaveOccurred())
		Expect(list.Layout(context, constraints)).Error().NotTo(HaveOccurred())
		Expect(calls).To(Equal(firstCalls))

		Expect(theme.SetDark(true)).To(Succeed())
		Expect(list.Layout(context, constraints)).Error().NotTo(HaveOccurred())
		Expect(calls).To(Equal(firstCalls + 1))
		Expect(list.style.FontSize).To(Equal(float32(30)))
		Expect(list.Layout(context, constraints)).Error().NotTo(HaveOccurred())
		Expect(calls).To(Equal(firstCalls + 1))
	})
})
