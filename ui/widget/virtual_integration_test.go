package widget_test

import (
	"fmt"
	"strconv"
	"strings"
	"testing/fstest"

	"github.com/metalgrid/weld/ui"
	"github.com/metalgrid/weld/ui/widget"
	ginkgo "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

// virtualRows generates stable IDs and cell contents on demand. Reversing or
// narrowing the range changes the index of a row without changing its ID.
type virtualRows struct {
	first, count int
	reversed     bool
	calls        int
	cells        int
}

func (m *virtualRows) RowCount() int {
	m.calls++
	return m.count
}

func (m *virtualRows) RowID(index int) ui.ID {
	m.calls++
	return virtualRowID(m.number(index))
}

func (m *virtualRows) IndexOf(id ui.ID) (int, bool) {
	m.calls++
	number, err := strconv.Atoi(string(id))
	if err != nil || number < m.first || number >= m.first+m.count || id != virtualRowID(number) {
		return 0, false
	}
	index := number - m.first
	if m.reversed {
		index = m.count - 1 - index
	}
	return index, true
}

func (m *virtualRows) CellText(row, column int) string {
	m.calls++
	m.cells++
	return virtualCellText(m.number(row), column)
}

func (m *virtualRows) number(index int) int {
	ginkgo.GinkgoHelper()
	if index < 0 || index >= m.count {
		ginkgo.Fail(fmt.Sprintf("model row index %d outside [0, %d)", index, m.count))
	}
	if m.reversed {
		index = m.count - 1 - index
	}
	return m.first + index
}

func virtualRowID(number int) ui.ID { return ui.ID(strconv.Itoa(number)) }

func virtualCellText(number, column int) string {
	return fmt.Sprintf("Row %d / %d", number, column)
}

type virtualFrame struct {
	*virtualRows
	view *widget.VirtualView
}

func newVirtualFrame(count int, table bool) *virtualFrame {
	model := &virtualRows{count: count}
	style := widget.DefaultStyle()
	if table {
		return &virtualFrame{model, widget.NewVirtualTable("records", []string{"Name", "Status"}, model, style, nil)}
	}
	return &virtualFrame{model, widget.NewVirtualList("records", model, style, nil)}
}

func (f *virtualFrame) layout() {
	ginkgo.GinkgoHelper()
	layout := &ui.LayoutContext{Measure: func(text, _ string, size float32) (ui.Size, error) {
		return ui.Size{Width: float32(len(text)) * size / 2, Height: size}, nil
	}}
	size := ui.Size{Width: 480, Height: 180}
	Expect(f.view.Layout(layout, ui.Constraints{Min: size, Max: size})).Error().NotTo(HaveOccurred())
}

func (f *virtualFrame) paint() virtualCommands {
	ginkgo.GinkgoHelper()
	before := f.calls
	ctx := ui.NewPaintContext(ui.Point{})
	f.view.Paint(ctx)
	Expect(f.calls).To(Equal(before), "Paint must not call any RowModel method")
	return ctx.Commands()
}

func (f *virtualFrame) bindCSS(css string) {
	ginkgo.GinkgoHelper()
	files := fstest.MapFS{
		"base.css":  {Data: []byte(css)},
		"light.css": {},
		"dark.css":  {},
	}
	Expect(widget.LoadThemeFS(files, "base.css", "light.css", "dark.css", f.view)).Error().NotTo(HaveOccurred())
}

func (f *virtualFrame) expectBoundedWork() {
	ginkgo.GinkgoHelper()
	// Allow overscan and repeated reads, but never a pass over the dataset.
	Expect(f.calls).To(BeNumerically("<=", 1_000), "model calls for a small viewport")
	f.calls = 0
}

type virtualCommands []ui.PaintCommand

func (commands virtualCommands) text(label string) ui.PaintCommand {
	ginkgo.GinkgoHelper()
	for _, command := range commands {
		if command.Type == ui.PaintText && command.Text == label {
			return command
		}
	}
	ginkgo.Fail(fmt.Sprintf("missing painted text %q", label))
	return ui.PaintCommand{}
}

func (commands virtualCommands) topRow() ui.PaintCommand {
	ginkgo.GinkgoHelper()
	var top ui.PaintCommand
	for _, command := range commands {
		if command.Type != ui.PaintText || !strings.HasPrefix(command.Text, "Row ") || !strings.HasSuffix(command.Text, " / 0") {
			continue
		}
		if clip := command.RenderClip(); clip != nil &&
			(command.Rect.Y >= clip.Y+clip.Height || command.Rect.Y+command.Rect.Height <= clip.Y) {
			continue
		}
		if top.Text == "" || command.Rect.Y < top.Rect.Y {
			top = command
		}
	}
	Expect(top.Text).NotTo(BeEmpty(), "expected a visible body row")
	return top
}

func (commands virtualCommands) expectColors(label string, ink, fill ui.Color) {
	ginkgo.GinkgoHelper()
	text := commands.text(label)
	Expect(text.Color).To(Equal(ink), "text color of %q", label)
	point := ui.Point{X: text.Rect.X + text.Rect.Width/2, Y: text.Rect.Y + text.Rect.Height/2}
	for _, command := range commands {
		if (command.Type == ui.PaintRect || command.Type == ui.PaintRoundedRect) &&
			command.Color == fill && command.Rect.Contains(point) {
			if clip := command.RenderClip(); clip == nil || clip.Contains(point) {
				return
			}
		}
	}
	ginkgo.Fail(fmt.Sprintf("missing fill %v behind %q", fill, label))
}

var _ = ginkgo.Describe("Virtual collections", func() {
	ginkgo.DescribeTable("bounds model work and jumps directly to a distant top row", func(count int, table bool) {
		frame := newVirtualFrame(count, table)
		frame.layout()
		frame.expectBoundedWork()
		initial := frame.paint()
		top := initial.topRow()
		Expect(top.Text).To(Equal(virtualCellText(0, 0)))

		target := count - 100
		Expect(frame.view.ScrollTo(virtualRowID(target))).To(Succeed())
		frame.layout()
		frame.expectBoundedWork()
		jumped := frame.paint()
		jumpedTop := jumped.topRow()
		Expect(jumpedTop).To(And(
			HaveField("Text", virtualCellText(target, 0)),
			HaveField("Rect.Y", top.Rect.Y),
		))
		if table {
			jumped.text(virtualCellText(target, 1))
			for _, column := range []string{"Name", "Status"} {
				header := jumped.text(column)
				Expect(header.Rect.Y).To(Equal(initial.text(column).Rect.Y), "scrolling moved the %s header", column)
				Expect(header.Rect.Y).To(BeNumerically("<", jumpedTop.Rect.Y))
			}
		}
	},
		ginkgo.Entry("list with 100,000 rows", 100_000, false),
		ginkgo.Entry("list with 1,000,000 rows", 1_000_000, false),
		ginkgo.Entry("table with 100,000 rows", 100_000, true),
		ginkgo.Entry("table with 1,000,000 rows", 1_000_000, true),
	)

	ginkgo.DescribeTable("keeps the top anchor and selection by ID after reordering and filtering", func(table bool) {
		frame := newVirtualFrame(100_000, table)
		frame.layout()
		frame.expectBoundedWork()
		const anchor, selected = 60_000, 60_001
		Expect(frame.view.Select(virtualRowID(selected))).To(Succeed())
		Expect(frame.view.ScrollTo(virtualRowID(anchor))).To(Succeed())
		frame.layout()
		frame.expectBoundedWork()
		top := frame.paint().topRow()
		Expect(top.Text).To(Equal(virtualCellText(anchor, 0)))
		Expect(frame.view.Selected()).To(Equal(virtualRowID(selected)))

		checkRefresh := func() {
			ginkgo.GinkgoHelper()
			Expect(frame.view.Refresh()).To(Succeed())
			frame.layout()
			frame.expectBoundedWork()
			Expect(frame.view.Selected()).To(Equal(virtualRowID(selected)))
			paint := frame.paint()
			Expect(paint.topRow()).To(And(HaveField("Text", top.Text), HaveField("Rect.Y", top.Rect.Y)))
			paint.text(virtualCellText(anchor-1, 0))
		}
		frame.reversed = true
		checkRefresh()

		frame.first, frame.count = 10_000, 70_000
		checkRefresh()
	}, ginkgo.Entry("list", false), ginkgo.Entry("table", true))

	ginkgo.It("requests exactly the cells that intersect a changing viewport", func() {
		frame := newVirtualFrame(1_000_000, true)
		ctx := &ui.LayoutContext{Measure: func(_, _ string, _ float32) (ui.Size, error) { return ui.Size{Width: 24, Height: 16}, nil }}
		for _, test := range []struct {
			height float32
			cells  int
		}{
			{0, 0}, {32, 0}, {33, 2}, {96, 4}, {96.5, 6}, {320, 18}, {64, 2},
		} {
			frame.cells = 0
			size := ui.Size{Width: 480, Height: test.height}
			Expect(frame.view.Layout(ctx, ui.Constraints{Max: size})).Error().NotTo(HaveOccurred())
			Expect(frame.cells).To(Equal(test.cells), "height %v", test.height)
			frame.paint()
		}
	})
	ginkgo.It("paints list row and selection colors from CSS", func() {
		frame := newVirtualFrame(2, false)
		frame.bindCSS(`
			list::part(row) { color: #234; background-color: #456; }
			list::part(selection) { color: #abc; background-color: #567; }
		`)
		frame.layout()
		Expect(frame.view.Select(virtualRowID(1))).To(Succeed())
		frame.layout()
		paint := frame.paint()
		paint.expectColors(virtualCellText(0, 0), ui.Color{R: 0x22, G: 0x33, B: 0x44, A: 255}, ui.Color{R: 0x44, G: 0x55, B: 0x66, A: 255})
		paint.expectColors(virtualCellText(1, 0), ui.Color{R: 0xaa, G: 0xbb, B: 0xcc, A: 255}, ui.Color{R: 0x55, G: 0x66, B: 0x77, A: 255})
	})

	ginkgo.It("paints data-table header and cell colors from CSS", func() {
		frame := newVirtualFrame(2, true)
		frame.bindCSS(`
			data-table::part(header) { color: #345; background-color: #456; }
			data-table::part(cell) { color: #678; background-color: #567; }
		`)
		frame.layout()
		paint := frame.paint()
		paint.expectColors("Name", ui.Color{R: 0x33, G: 0x44, B: 0x55, A: 255}, ui.Color{R: 0x44, G: 0x55, B: 0x66, A: 255})
		paint.expectColors(virtualCellText(0, 0), ui.Color{R: 0x66, G: 0x77, B: 0x88, A: 255}, ui.Color{R: 0x55, G: 0x66, B: 0x77, A: 255})
	})
})
