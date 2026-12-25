package widget

import (
	"github.com/metalgrid/weld/ui"
	ginkgo "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

var _ = ginkgo.Describe("File themes on DataTable parts", func() {
	ginkgo.It("keeps the last committed header and cell colors when either layout mode fails", func() {
		table := NewDataTable("grid", []string{"Name"}, [][]string{{"Alpha"}}, DefaultStyle())
		expectPartColorLayoutCommit(table, func() []partColors { return []partColors{table.headerColors, table.cellColors} })
	})

	ginkgo.It("styles headers and present cells independently without changing geometry or text clips", func() {
		table := NewDataTable("grid", []string{"Name", "Status"}, [][]string{{"Alpha", ""}, {"Beta"}}, DefaultStyle())
		paths := newFileThemePaths(`
			data-table { padding: 2px; font-size: 10px; indicator-size: 10px; color: #123; }
			data-table:hover::part(header) { color: #345; background-color: #456; }
			data-table:hover::part(cell) { color: #678; background-color: #567; }
			data-table:hover:focus::part(header), data-table:hover:focus::part(cell) {
				background-color: transparent;
			}
		`, "", "")
		Expect(paths.load(table)).Error().NotTo(HaveOccurred())
		layout := &ui.LayoutContext{Measure: func(text, _ string, _ float32) (ui.Size, error) {
			if text == "" {
				return ui.Size{}, nil
			}
			return ui.Size{Width: 12, Height: 10}, nil
		}}
		constraints := ui.Constraints{Max: ui.Size{Width: 32, Height: 46}}
		size, err := table.Layout(layout, constraints)
		Expect(err).NotTo(HaveOccurred())
		before := hostPaintCommands(table)
		Expect(before).To(HaveLen(5))
		table.SetStateMetadata(ui.StateMetadata{Hover: true})
		Expect(table.Layout(layout, constraints)).To(Equal(size))
		after := hostPaintCommands(table)
		Expect(after).To(HaveLen(10))
		Expect(after[0]).To(Equal(before[0]))
		viewport := ui.Rect{X: 2, Y: 2, Width: 28, Height: 42}
		fill := func(red uint8, rect ui.Rect) OmegaMatcher {
			return And(HaveField("Type", ui.PaintRect), HaveField("Color.R", red), HaveField("Rect", rect), HaveField("Clip", Equal(&viewport)))
		}
		Expect(after[1]).To(fill(0x44, ui.Rect{X: 2, Y: 2, Width: 16, Height: 16}))
		Expect(after[3]).To(fill(0x44, ui.Rect{X: 18, Y: 2, Width: 16, Height: 16}))
		Expect(after[5]).To(fill(0x55, ui.Rect{X: 2, Y: 18, Width: 16, Height: 16}))
		// The empty cell gets a fill, but the missing cell in the ragged row does not.
		Expect(after[7]).To(fill(0x55, ui.Rect{X: 18, Y: 18, Width: 16, Height: 16}))
		Expect(after[8]).To(fill(0x55, ui.Rect{X: 2, Y: 34, Width: 16, Height: 16}))
		for i, index := range []int{2, 4, 6, 9} {
			want := before[i+1]
			want.Color = ui.Color{R: 0x33, G: 0x44, B: 0x55, A: 255}
			if i >= 2 {
				want.Color = ui.Color{R: 0x66, G: 0x77, B: 0x88, A: 255}
			}
			Expect(after[index]).To(Equal(want))
		}
		table.SetStateMetadata(ui.StateMetadata{Hover: true, Focus: true})
		Expect(table.Layout(layout, constraints)).To(Equal(size))
		Expect(hostPaintCommands(table)).To(Equal([]ui.PaintCommand{after[0], after[2], after[4], after[6], after[9]}))
	})
})
