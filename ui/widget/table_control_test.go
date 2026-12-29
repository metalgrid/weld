package widget

import (
	"math"
	"strconv"

	"github.com/metalgrid/weld/internal/editor"
	"github.com/metalgrid/weld/ui"
	ginkgo "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

type tableRecords struct {
	count, reads int
	reverse      bool
}

func (m *tableRecords) RowCount() int { return m.count }
func (m *tableRecords) index(i int) int {
	if m.reverse {
		return m.count - 1 - i
	}
	return i
}
func (m *tableRecords) RowID(i int) ui.ID { return ui.ID(strconv.Itoa(m.index(i))) }
func (m *tableRecords) IndexOf(id ui.ID) (int, bool) {
	i, err := strconv.Atoi(string(id))
	return m.index(i), err == nil && i >= 0 && i < m.count
}
func (m *tableRecords) CellText(row, column int) string {
	m.reads++
	if column == 1 {
		return "duplicate"
	}
	return "row " + string(m.RowID(row))
}

var _ = ginkgo.Describe("Interactive table routing", func() {
	var table *Table
	var model *tableRecords
	var router *ui.Router
	var selections []TableCell
	var sorts []bool
	var widths []float32
	var cols []TableColumn
	bounds := ui.Constraints{Max: ui.Size{Width: 240, Height: 180}}
	layout := func() { Expect(table.Layout(nil, bounds)).To(Equal(bounds.Max)) }
	pointer := func(kind ui.EventType, x, y float32) bool {
		handled, err := router.Route(ui.Event{Target: table.ID(), Type: kind, Pointer: ui.Point{X: x, Y: y}})
		Expect(err).NotTo(HaveOccurred())
		return handled
	}
	click := func(x, y float32) { pointer(ui.EventPointerDown, x, y); pointer(ui.EventPointerUp, x, y) }
	key := func(k ui.Key) bool {
		handled, err := router.Route(ui.Event{Type: ui.EventKeyDown, Key: k})
		Expect(err).NotTo(HaveOccurred())
		return handled
	}
	ginkgo.BeforeEach(func() {
		selections, sorts, widths = nil, nil, nil
		model = &tableRecords{count: 100000}
		cols = []TableColumn{{ID: "name", Title: "Name", Width: 120, Sortable: true}, {ID: "status", Title: "Status", Width: 120}, {ID: "other", Title: "Other", Width: 120}}
		table = NewTable("data", cols, model, DefaultStyle(), TableOptions{
			AccessibilityName: "Results",
			RowEnabled:        func(id ui.ID) bool { return id != "1" },
			OnSelect:          func(c TableCell) { selections = append(selections, c) },
			OnSort: func(id ui.ID, desc bool) {
				Expect(id).To(Equal(ui.ID("name")))
				sorts = append(sorts, desc)
				model.reverse = !model.reverse
				Expect(table.Refresh()).To(Succeed())
			},
			OnResize: func(id ui.ID, w float32) { Expect(id).To(Equal(ui.ID("name"))); widths = append(widths, w) },
		})
		router = &ui.Router{}
		Expect(router.Register(table)).To(Succeed())
		layout()
		Expect(router.Focus(table.ID())).To(Succeed())
	})
	ginkgo.It("navigates by stable keys across disabled rows and both axes", func() {
		Expect(key("ArrowDown")).To(BeTrue())
		Expect(table.Selected()).To(Equal(TableCell{"0", "name"}))
		Expect(key("ArrowDown")).To(BeTrue())
		Expect(table.Selected()).To(Equal(TableCell{"2", "name"}))
		Expect(key("ArrowRight")).To(BeTrue())
		Expect(key("ArrowRight")).To(BeTrue())
		Expect(table.x).To(BeNumerically(">", 0))
		Expect(key("End")).To(BeTrue())
		layout()
		Expect(table.Selected()).To(Equal(TableCell{"99999", "other"}))
		Expect(table.cellRect(table.Selected()).Width).To(BeNumerically(">", 0))
		editor.SetKeys(router, editor.Modifiers{Shift: true})
		Expect(key("Space")).To(BeTrue())
		Expect(table.Selected()).To(Equal(TableCell{Row: "99999"}))
		Expect(model.reads).To(BeNumerically("<", 60))
		Expect(selections).To(HaveLen(6))
	})
	ginkgo.It("pages to the furthest enabled row before a locked boundary", func() {
		table.options.RowEnabled = func(id ui.ID) bool { return id != "99999" && id != "0" }
		Expect(table.Select(TableCell{"99996", "name"})).To(Succeed())
		key("PageDown")
		Expect(table.Selected().Row).To(Equal(ui.ID("99998")))
		Expect(table.Select(TableCell{"3", "name"})).To(Succeed())
		key("PageUp")
		Expect(table.Selected().Row).To(Equal(ui.ID("1")))
	})
	ginkgo.It("keeps selection across sort and clears a filtered selection", func() {
		click(10, 48)
		Expect(table.Selected()).To(Equal(TableCell{"0", "name"}))
		click(12, 10)
		layout()
		Expect(table.Selected()).To(Equal(TableCell{"0", "name"}))
		_, row, col := table.selectionInfo()
		Expect(row).To(Equal(model.count))
		Expect(col).To(Equal(1))
		click(12, 10)
		Expect(sorts).To(Equal([]bool{false, true}))
		model.count = 0
		Expect(table.Refresh()).To(Succeed())
		layout()
		Expect(table.Selected()).To(BeZero())
		Expect(selections).To(HaveLen(1))
	})
	ginkgo.It("rejects stale cell and header releases after refresh", func() {
		for _, y := range []float32{48, 10} {
			pointer(ui.EventPointerDown, 12, y)
			model.reverse = !model.reverse
			Expect(table.Refresh()).To(Succeed())
			layout()
			pointer(ui.EventPointerUp, 12, y)
		}
		Expect(sorts).To(BeEmpty())
		Expect(selections).To(BeEmpty())
	})
	ginkgo.It("resizes only the captured column, clamps its minimum and leaves the caller schema unchanged", func() {
		Expect(table.CursorAt(ui.Point{X: 120, Y: 10})).To(Equal(ui.CursorEWResize))
		pointer(ui.EventPointerDown, 120, 10)
		Expect(editor.CapturedCursor(router)).NotTo(BeZero())
		pointer(ui.EventPointerMove, 150, 115)
		layout()
		pointer(ui.EventPointerUp, 2, 115)
		Expect(widths).To(Equal([]float32{150, 48}))
		Expect(table.ColumnWidth("name")).To(BeEquivalentTo(48))
		Expect(table.ColumnWidth("other")).To(BeEquivalentTo(120))
		Expect(cols[0].Width).To(BeEquivalentTo(120))
		Expect(sorts).To(BeEmpty())
	})
	ginkgo.It("rejects bad selections, dimensions, and duplicate column keys", func() {
		Expect(table.Select(TableCell{"3", "status"})).To(Succeed())
		for _, cell := range []TableCell{{"1", "status"}, {"100000", "status"}, {"3", "unknown"}} {
			Expect(table.Select(cell)).To(HaveOccurred())
			Expect(table.Selected()).To(Equal(TableCell{"3", "status"}))
		}
		for _, w := range []float32{-1, 0, 47, float32(math.NaN()), float32(math.Inf(1))} {
			Expect(table.SetColumnWidth("status", w)).To(HaveOccurred())
		}
		Expect(selections).To(BeEmpty())
		cols[2].ID = cols[1].ID
		bad := NewTable("bad", cols, model, DefaultStyle(), TableOptions{})
		Expect(bad.Layout(nil, bounds)).Error().To(HaveOccurred())
	})
	ginkgo.It("publishes only the explicit name and selection coordinates without reading cells", func() {
		Expect(table.Select(TableCell{"3", "status"})).To(Succeed())
		reads := model.reads
		name, row, col := table.selectionInfo()
		Expect(name).To(Equal("Results"))
		Expect(row).To(Equal(4))
		Expect(col).To(Equal(2))
		Expect(model.reads).To(Equal(reads))
	})
})
