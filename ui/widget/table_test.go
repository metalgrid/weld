package widget

import (
	"math"

	"github.com/metalgrid/weld/ui"
	ginkgo "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

var _ = ginkgo.Describe("DataTable", func() {
	ginkgo.It("copies construction-time schema and rows", func() {
		columns := []string{"Name"}
		rows := [][]string{{"Ada"}}
		table := NewDataTable(ui.ID("table"), columns, rows, DefaultStyle())
		columns[0] = "Changed"
		rows[0][0] = "Changed"

		Expect(table.Columns()).To(Equal([]string{"Name"}))
		Expect(table.Rows()).To(Equal([][]string{{"Ada"}}))
		returned := table.Rows()
		returned[0][0] = "Mutated"
		Expect(table.Rows()).To(Equal([][]string{{"Ada"}}))
	})

	ginkgo.It("paints headers and ragged rows without interaction state", func() {
		table := NewDataTable(ui.ID("table"), []string{"Name", "Value"}, [][]string{
			nil,
			{"Ada"},
			{"Grace", "1"},
		}, DefaultStyle())
		_, err := table.Layout(nil, ui.Constraints{Max: ui.Size{Width: 500, Height: 500}})
		Expect(err).NotTo(HaveOccurred())
		context := ui.NewPaintContext(ui.Point{})
		table.Paint(context)
		texts := make([]string, 0)
		for _, command := range context.Commands() {
			if command.Type == ui.PaintText {
				texts = append(texts, command.Text)
			}
		}
		Expect(texts).To(ConsistOf("Name", "Value", "Ada", "Grace", "1"))
		for _, event := range []ui.Event{
			{Type: ui.EventPointerUp, Target: table.ID()},
			{Type: ui.EventMouseWheel, Target: table.ID()},
			{Type: ui.EventKeyDown, Target: table.ID(), Key: "ArrowDown"},
		} {
			Expect(table.HandleEvent(nil, event)).To(BeFalse())
		}
	})

	ginkgo.It("rejects rows that exceed the schema", func() {
		table := NewDataTable(ui.ID("table"), []string{"Name"}, [][]string{{"Ada", "extra"}}, DefaultStyle())
		_, err := table.Layout(nil, ui.Constraints{Max: ui.Size{Width: 500, Height: 500}})
		Expect(err).To(MatchError(ContainSubstring("row 0")))
	})

	ginkgo.It("rejects invalid layout dimensions", func() {
		cases := []ui.Constraints{
			{Max: ui.Size{Width: -1, Height: 10}},
			{Min: ui.Size{Width: float32(math.NaN())}, Max: ui.Size{Width: 10, Height: 10}},
			{Min: ui.Size{Width: 20, Height: 10}, Max: ui.Size{Width: 10, Height: 10}},
			{Max: ui.Size{Width: float32(math.Inf(1)), Height: 10}},
		}
		for _, constraints := range cases {
			table := NewDataTable(ui.ID("table"), []string{"Name"}, nil, DefaultStyle())
			_, err := table.Layout(nil, constraints)
			Expect(err).To(HaveOccurred())
		}
	})

	ginkgo.It("uses resolved dimensions and clipped paint without replacing legacy defaults", func() {
		defaults := DefaultStyle()
		defaults.FontSize, defaults.Padding, defaults.IndicatorSize = 10, 1, 4
		table := NewDataTable("table", []string{"A", "B"}, [][]string{{"row"}}, defaults)
		constraints := ui.Constraints{Max: ui.Size{Width: 100, Height: 100}}
		context := &ui.LayoutContext{Measure: func(_, _ string, size float32) (ui.Size, error) {
			return ui.Size{Width: 2 * size, Height: size}, nil
		}}
		Expect(table.Layout(context, constraints)).To(Equal(ui.Size{Width: 44, Height: 28}))
		sheet, err := ui.ParseStyleSheet(`data-table { padding: invalid; }`)
		Expect(err).NotTo(HaveOccurred())
		context.StyleSheet = sheet
		Expect(table.Layout(context, constraints)).Error().To(MatchError(ContainSubstring("invalid stylesheet")))

		style := defaults
		style.FontPath, style.Padding = "typed", 2
		style.Margin = ui.Edges{Left: 4, Right: 1, Top: 3, Bottom: 2}
		style.Background = &ui.NineTile{Path: "typed.png"}
		style.TextColor = ui.Color{B: 200, A: 255}
		clipped := ui.Constraints{Max: ui.Size{Width: 39, Height: 24}}
		Expect(table.LayoutResolved(context, clipped, style)).To(Equal(clipped.Max))
		style.Background.Path = "updated.png"

		paint := ui.NewPaintContext(ui.Point{})
		table.Paint(paint)
		background := ui.Rect{X: 4, Y: 3, Width: 34, Height: 19}
		first := ui.Rect{X: 8, Y: 7, Width: 20, Height: 12}
		second := ui.Rect{X: 32, Y: 7, Width: 4, Height: 12}
		Expect(paint.Commands()).To(Equal([]ui.PaintCommand{
			{Type: ui.PaintNineTile, Rect: background, NineTile: &ui.NineTile{Path: "typed.png"}, Clip: &background},
			{Type: ui.PaintText, Rect: ui.Rect{X: 8, Y: 7, Width: 20, Height: 10}, Text: "A", FontPath: "typed", FontSize: 10, Color: style.TextColor, Clip: &first},
			{Type: ui.PaintText, Rect: ui.Rect{X: 32, Y: 7, Width: 20, Height: 10}, Text: "B", FontPath: "typed", FontSize: 10, Color: style.TextColor, Clip: &second},
		}))

		style.FontSize, style.Padding = 15, 3
		Expect(table.LayoutResolved(context, constraints, style)).To(Equal(ui.Size{Width: 77, Height: 53}))
		paint = ui.NewPaintContext(ui.Point{})
		table.Paint(paint)
		Expect(paint.Commands()).To(HaveLen(4))
		Expect(paint.Commands()[0].NineTile.Path).To(Equal("updated.png"))
		Expect(paint.Commands()[3].Text).To(Equal("row"))
		var router ui.Router
		Expect(router.Register(table)).To(Succeed())
		Expect(router.Route(ui.Event{Type: ui.EventPointerDown, Target: table.ID()})).To(BeFalse())
		Expect(router.Focused()).To(BeEmpty())

		Expect(table.Layout(context, constraints)).Error().To(MatchError(ContainSubstring("invalid stylesheet")))
		context.StyleSheet = nil
		Expect(table.Layout(context, constraints)).To(Equal(ui.Size{Width: 44, Height: 28}))
	})

	ginkgo.It("keeps constraints and schema validation for resolved layouts", func() {
		style := DefaultStyle()
		table := NewDataTable("table", []string{"A"}, [][]string{{"one", "extra"}}, style)
		Expect(table.LayoutResolved(nil, ui.Constraints{Max: ui.Size{Width: -1}}, style)).Error().To(MatchError(ContainSubstring("maximum width must not be negative")))
		style.FontSize = float32(math.Inf(1))
		Expect(table.LayoutResolved(nil, ui.Constraints{}, style)).Error().To(MatchError(ContainSubstring("style dimensions must be finite")))
		Expect(table.LayoutResolved(nil, ui.Constraints{}, DefaultStyle())).Error().To(MatchError(ContainSubstring("row 0")))
	})

	ginkgo.It("clips cells and paints exact outer boundaries", func() {
		style := DefaultStyle()
		style.Padding = 0
		style.IndicatorSize = 4
		style.FontSize = 10
		newTable := func() *DataTable {
			return NewDataTable(ui.ID("table"), []string{"A", "B"}, [][]string{{"long", "x"}}, style)
		}

		table := newTable()
		_, err := table.Layout(nil, ui.Constraints{
			Min: ui.Size{Width: 20, Height: 10},
			Max: ui.Size{Width: 20, Height: 10},
		})
		Expect(err).NotTo(HaveOccurred())
		context := ui.NewPaintContext(ui.Point{})
		table.Paint(context)
		for _, command := range context.Commands() {
			Expect(command.Clip).NotTo(BeNil())
			Expect(command.Clip.Width).To(BeNumerically(">=", 0))
			Expect(command.Clip.Height).To(BeNumerically(">=", 0))
			Expect(command.Clip.X + command.Clip.Width).To(BeNumerically("<=", 20))
			Expect(command.Clip.Y + command.Clip.Height).To(BeNumerically("<=", 10))
		}

		table = newTable()
		size, err := table.Layout(nil, ui.Constraints{Max: ui.Size{Width: 500, Height: 500}})
		Expect(err).NotTo(HaveOccurred())
		table = newTable()
		_, err = table.Layout(nil, ui.Constraints{Min: size, Max: size})
		Expect(err).NotTo(HaveOccurred())
		context = ui.NewPaintContext(ui.Point{})
		table.Paint(context)
		boundaryPainted := false
		for _, command := range context.Commands() {
			if command.Type == ui.PaintText && command.Text == "x" {
				Expect(command.Clip).NotTo(BeNil())
				Expect(command.Clip.X + command.Clip.Width).To(BeNumerically("~", size.Width, 0.001))
				Expect(command.Clip.Y + command.Clip.Height).To(BeNumerically("~", size.Height, 0.001))
				boundaryPainted = true
			}
		}
		Expect(boundaryPainted).To(BeTrue())
	})
})
