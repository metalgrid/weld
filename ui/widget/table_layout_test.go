package widget

import (
	"errors"
	"strconv"
	"testing/fstest"

	"github.com/metalgrid/weld/ui"
	ginkgo "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

type layoutTableModel struct {
	count int
	reads [][2]int
}

func (m *layoutTableModel) RowCount() int { return m.count }

func (*layoutTableModel) RowID(row int) ui.ID { return ui.ID(strconv.Itoa(row)) }

func (m *layoutTableModel) IndexOf(id ui.ID) (int, bool) {
	i, err := strconv.Atoi(string(id))
	return i, err == nil && i >= 0 && i < m.count
}

func (m *layoutTableModel) CellText(row, column int) string {
	m.reads = append(m.reads, [2]int{row, column})
	return "data"
}

var _ = ginkgo.Describe("Interactive table layout", func() {
	var table *Table
	var model *layoutTableModel
	var ctx *ui.LayoutContext
	var limits ui.Constraints
	var style Style

	ginkgo.BeforeEach(func() {
		style = DefaultStyle()
		style.Padding, style.IndicatorSize = 0, 8
		style.Margin = ui.Edges{Left: 3, Top: 2}
		model = &layoutTableModel{count: 4}
		ctx = &ui.LayoutContext{Measure: func(text, _ string, _ float32) (ui.Size, error) {
			return ui.Size{Width: 4 * float32(len(text)), Height: 10}, nil
		}}
		limits = ui.Constraints{Max: ui.Size{Width: 133, Height: 47}}
		table = NewTable("grid", []TableColumn{
			{ID: "a", Title: "A", Width: 64}, {ID: "b", Title: "B", Width: 64, Sortable: true},
		}, model, style, TableOptions{})
	})

	ginkgo.It("allocates a second gutter when the first causes overflow and clamps both scroll axes", func() {
		Expect(table.Layout(ctx, limits)).To(Equal(limits.Max))
		Expect(table.frame.header).To(Equal(ui.Rect{Width: 122, Height: 10}))
		Expect(table.frame.body).To(Equal(ui.Rect{Y: 10, Width: 122, Height: 27}))
		Expect(table.frame.bar.track).To(Equal(ui.Rect{X: 122, Y: 10, Width: 8, Height: 27}))
		Expect(table.frame.horizontal.track).To(Equal(ui.Rect{Y: 37, Width: 122, Height: 8}))
		Expect(table.frame.starts).To(Equal([]float32{0, 64}))

		table.x = 100
		Expect(table.ScrollTo("3")).To(Succeed())
		Expect(table.Layout(ctx, limits)).Error().NotTo(HaveOccurred())
		Expect(table.x).To(Equal(float32(6)))
		Expect(table.rows.first).To(Equal(1))
		Expect(table.inset).To(Equal(float64(3)))
		Expect(table.cellAt(ui.Point{X: 58, Y: 5})).To(Equal(TableCell{Column: "b"}))
		Expect(table.cellAt(ui.Point{X: 57, Y: 10})).To(Equal(TableCell{Row: "1", Column: "a"}))
		Expect(table.cellAt(ui.Point{X: 58, Y: 10})).To(Equal(TableCell{Row: "1", Column: "b"}))
		Expect(table.cellRect(TableCell{Row: "1", Column: "a"})).To(Equal(ui.Rect{X: -6, Y: 7, Width: 64, Height: 10}))
		Expect(table.cellAt(ui.Point{X: 122, Y: 15})).To(BeZero())
		Expect(table.cellAt(ui.Point{X: 2, Y: 39})).To(BeZero())

		Expect(table.Layout(ctx, ui.Constraints{Max: ui.Size{Width: 140, Height: 52}})).Error().NotTo(HaveOccurred())
		Expect(table.x).To(BeZero())
		Expect(table.rows.first).To(BeZero())
		Expect(table.frame.bar.track.Width).To(BeZero())
		Expect(table.frame.horizontal.track.Height).To(BeZero())
		Expect(table.cellAt(ui.Point{X: 129, Y: 15})).To(BeZero())
	})

	ginkgo.It("reads only visible rows and columns when the viewport is scrolled", func() {
		model.count = 1_000_000
		limits.Max.Width = 53
		table.x = 64
		Expect(table.ScrollTo("999990")).To(Succeed())
		Expect(table.Layout(ctx, limits)).Error().NotTo(HaveOccurred())
		Expect(model.reads).To(Equal([][2]int{{999990, 1}, {999991, 1}, {999992, 1}}))
		paint := ui.NewPaintContext(ui.Point{})
		table.Paint(paint)
		Expect(model.reads).To(HaveLen(3))
		for _, cmd := range paint.Commands() {
			if cmd.Type == ui.PaintText && cmd.Text == "data" {
				clip := cmd.RenderClip()
				Expect(clip).NotTo(BeNil())
				Expect(clip.Y).To(BeNumerically(">=", 12))
				Expect(clip.X + clip.Width).To(BeNumerically("<=", 45))
				Expect(clip.Y + clip.Height).To(BeNumerically("<=", 39))
			}
		}
	})

	ginkgo.It("applies part colors to one cell or the entire selected row, and keeps disabled styling distinct", func() {
		table.options.RowEnabled = func(row ui.ID) bool { return row != "1" }
		files := fstest.MapFS{
			"base.css": {Data: []byte(`
				data-table::part(header) { color: #08090a; }
				data-table::part(selection) { background-color: #152535; }
				data-table::part(disabled) { color: #112233; }
			`)},
			"light.css": {}, "dark.css": {},
		}
		Expect(LoadThemeFS(files, "base.css", "light.css", "dark.css", table)).Error().NotTo(HaveOccurred())
		limits.Max = ui.Size{Width: 140, Height: 52}
		selectionRects := func() []ui.Rect {
			paint := ui.NewPaintContext(ui.Point{})
			table.Paint(paint)
			var rects []ui.Rect
			for _, cmd := range paint.Commands() {
				if cmd.Type == ui.PaintRect && cmd.Color == (ui.Color{R: 0x15, G: 0x25, B: 0x35, A: 255}) {
					rects = append(rects, cmd.Rect)
				}
			}
			return rects
		}
		Expect(table.Layout(ctx, limits)).Error().NotTo(HaveOccurred())
		Expect(table.Select(TableCell{Row: "0", Column: "b"})).To(Succeed())
		table.sortColumn = "b"
		Expect(table.Layout(ctx, limits)).Error().NotTo(HaveOccurred())
		Expect(selectionRects()).To(Equal([]ui.Rect{{X: 67, Y: 12, Width: 64, Height: 10}}))
		paint := ui.NewPaintContext(ui.Point{})
		table.Paint(paint)
		var indicators, disabled int
		for _, cmd := range paint.Commands() {
			if cmd.Type == ui.PaintRect && cmd.Color == (ui.Color{R: 8, G: 9, B: 10, A: 255}) {
				indicators++
			}
			if cmd.Type == ui.PaintText && cmd.Color == (ui.Color{R: 0x11, G: 0x22, B: 0x33, A: 255}) {
				disabled++
			}
		}
		Expect(indicators).To(Equal(3))
		Expect(disabled).To(Equal(2))
		Expect(table.Select(TableCell{Row: "0"})).To(Succeed())
		Expect(table.Layout(ctx, limits)).Error().NotTo(HaveOccurred())
		Expect(selectionRects()).To(Equal([]ui.Rect{{X: 3, Y: 12, Width: 64, Height: 10}, {X: 67, Y: 12, Width: 64, Height: 10}}))
	})

	ginkgo.It("preserves the last layout when a caption measurement fails", func() {
		Expect(table.Layout(ctx, limits)).Error().NotTo(HaveOccurred())
		previous := table.frame
		measure := ctx.Measure
		ctx.Measure = func(text, font string, size float32) (ui.Size, error) {
			if text == "data" {
				return ui.Size{}, errors.New("unavailable metrics")
			}
			return measure(text, font, size)
		}
		Expect(table.LayoutResolved(ctx, limits, style)).Error().To(MatchError(ContainSubstring("unavailable metrics")))
		Expect(table.frame).To(Equal(previous))
	})
})
