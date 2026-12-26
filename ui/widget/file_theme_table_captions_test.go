package widget

import (
	"errors"
	"slices"
	"unicode/utf8"

	"github.com/metalgrid/weld/ui"
	ginkgo "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

var _ = ginkgo.Describe("Fitted DataTable captions", func() {
	ginkgo.It("opts in per part and fits with CSS insets without resizing cells or the viewport", func() {
		table := NewDataTable("grid", []string{"Name", "Type"}, [][]string{{"abcdefgh", "X"}, {"Short"}}, DefaultStyle())
		paths := newFileThemePaths(`
			data-table { padding: 2px; font-size: 10px; indicator-size: 10px; }
			data-table::part(header) { color: #123; background-color: #345; padding: 1px 8px 3px 4px; }
			data-table:hover::part(header) { justify-content: end; }
			data-table:focus::part(cell) { justify-content: center; padding: 1px 8px 3px 4px; }
		`, "", "")
		Expect(paths.load(table)).Error().NotTo(HaveOccurred())
		counts := make(map[string]int)
		layout := &ui.LayoutContext{Measure: func(text, _ string, _ float32) (ui.Size, error) {
			counts[text]++
			return ui.Size{Width: float32(utf8.RuneCountInString(text)) * 8, Height: 10}, nil
		}}
		caps := ui.Constraints{Max: ui.Size{Width: 200, Height: 200}}
		natural, err := table.Layout(layout, caps)
		Expect(err).NotTo(HaveOccurred())
		Expect(natural).To(Equal(ui.Size{Width: 108, Height: 52}))
		caps.Max = ui.Size{Width: 95, Height: 44}
		size, err := table.Layout(layout, caps)
		Expect(err).NotTo(HaveOccurred())
		plain := hostPaintCommands(table)
		Expect(plain[2].Rect).To(Equal(ui.Rect{X: 4, Y: 4, Width: 32, Height: 10}))
		Expect(counts).NotTo(HaveKey("abcdef…"), "padding alone must not trigger fitting")

		table.SetStateMetadata(ui.StateMetadata{Hover: true})
		Expect(table.Layout(layout, caps)).To(Equal(size))
		headers := hostPaintCommands(table)
		Expect(headers[2]).To(And(HaveField("Text", "Name"), HaveField("Rect", ui.Rect{X: 30, Y: 4, Width: 32, Height: 10}),
			HaveField("Clip", Equal(new(ui.Rect{X: 6, Y: 3, Width: 56, Height: 12})))))
		Expect(headers[4]).To(And(HaveField("Text", "Ty…"), HaveField("Clip", Equal(new(ui.Rect{X: 74, Y: 3, Width: 19, Height: 12})))))
		Expect(headers[5:]).To(Equal(plain[5:]), "the body is not opted in")
		Expect(headers[1]).To(Equal(plain[1]))
		Expect(headers[3]).To(Equal(plain[3]))

		table.SetStateMetadata(ui.StateMetadata{Focus: true})
		clear(counts)
		Expect(table.Layout(layout, caps)).To(Equal(size))
		body := hostPaintCommands(table)
		Expect(body[:5]).To(Equal(plain[:5]), "the header is not opted in")
		Expect(body[5]).To(And(HaveField("Text", "abcdef…"), HaveField("Rect", ui.Rect{X: 6, Y: 20, Width: 56, Height: 10})))
		Expect(body[7]).To(And(HaveField("Text", "Short"), HaveField("Clip", Equal(new(ui.Rect{X: 6, Y: 35, Width: 56, Height: 7})))))
		Expect(counts["abcdefgh"]).To(Equal(1), "reuse natural width metrics")
		Expect(counts["abcdef…"]).To(Equal(1))
		Expect(table.Layout(layout, ui.Constraints{Max: ui.Size{Width: 200, Height: 200}})).To(Equal(natural))
		Expect(table.LayoutResolved(layout, caps, Style{Padding: 2, FontSize: 10, IndicatorSize: 10})).To(Equal(size))
		Expect(slices.ContainsFunc(hostPaintCommands(table), func(c ui.PaintCommand) bool { return c.Text == "abcdefgh" })).To(BeTrue())
	})

	ginkgo.It("retains the last successful frame when a fitted probe or ordinary measurement fails", func() {
		table := NewDataTable("grid", []string{"Name"}, [][]string{{"abcdefgh"}}, DefaultStyle())
		paths := newFileThemePaths(`
			data-table { padding: 2px; font-size: 10px; }
			data-table::part(cell) { justify-content: start; padding: 0 6px; color: #123; }
			data-table:hover { padding: 3px; }
			data-table:hover::part(cell) { justify-content: end; padding: 0 8px; color: #456; }
		`, "", "")
		Expect(paths.load(table)).Error().NotTo(HaveOccurred())
		failure := errors.New("table measurement failed")
		var fail string
		layout := &ui.LayoutContext{Measure: func(text, _ string, _ float32) (ui.Size, error) {
			if text == fail {
				return ui.Size{}, failure
			}
			return ui.Size{Width: float32(utf8.RuneCountInString(text)) * 8, Height: 10}, nil
		}}
		caps := ui.Constraints{Max: ui.Size{Width: 200, Height: 200}}
		_, err := table.Layout(layout, caps)
		Expect(err).NotTo(HaveOccurred())
		before := hostPaintCommands(table)
		Expect(before).To(ContainElement(HaveField("Text", "abcdef…")))
		table.SetStateMetadata(ui.StateMetadata{Hover: true})
		fail = "abcdef…"
		_, err = table.Layout(layout, caps)
		Expect(err).To(MatchError(failure))
		Expect(hostPaintCommands(table)).To(Equal(before))

		fail = "abcdefgh"
		_, err = table.LayoutResolved(layout, caps, Style{Padding: 10, FontSize: 20})
		Expect(err).To(MatchError(failure))
		Expect(hostPaintCommands(table)).To(Equal(before))
	})
})
