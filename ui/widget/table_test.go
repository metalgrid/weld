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
