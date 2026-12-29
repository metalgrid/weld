package window

import (
	"github.com/metalgrid/weld/internal/semantics"
	"github.com/metalgrid/weld/internal/tablesem"
	"github.com/metalgrid/weld/ui"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

type fakeAccessibleTable struct {
	*testElement
	tablesem.Slot
	name        string
	row, column int
	reads       int
}

func (t *fakeAccessibleTable) selectionInfo() (name string, row, column int) {
	t.reads++
	return t.name, t.row, t.column
}

func (t *fakeAccessibleTable) Paint(ctx *ui.PaintContext) {
	if t.name != "" {
		ctx.ReportAccessibilityBounds(t.ID(), ui.Rect{Width: 40, Height: 20})
	}
}

var _ = Describe("Table accessibility snapshots", func() {
	It("joins one live named table leaf to its last clipped, presented bounds through nested spacing", func() {
		p := &fakePlatform{size: testViewport}
		table := &fakeAccessibleTable{testElement: &testElement{id: "files"}}
		inner := ui.NewSpaced(table, ui.Edges{Left: 5}, ui.Edges{Top: 6})
		root := ui.NewSpaced(inner, ui.Edges{Top: 3}, ui.Edges{Left: 7})
		// Bind after wrapping to verify that Spaced forwards the slot, not a copy.
		tablesem.Bind(&table.Slot, table.selectionInfo)
		w, err := newWindow(p, root)
		Expect(err).NotTo(HaveOccurred())
		Expect(w.layout(p.size)).To(Succeed())
		present := func(clip ui.Rect) accessibilityFrame {
			ctx := ui.NewPaintContext(ui.Point{})
			ctx.EnableAccessibilityBounds()
			ctx.SetClip(clip)
			root.Paint(ctx)
			return w.input.captureAccessibilityFrame(ctx, p.size)
		}
		build := func(frame accessibilityFrame) semantics.Snapshot {
			snapshot, err := w.input.accessibilitySnapshot(&w.router, "Files", frame)
			Expect(err).NotTo(HaveOccurred())
			return snapshot
		}

		viewport := ui.Rect{Width: p.size.Width, Height: p.size.Height}
		unnamed := present(viewport)
		table.name = "  File list  "
		Expect(build(unnamed).Nodes()).To(HaveLen(1), "opting in requires presented bounds")
		Expect(build(present(ui.Rect{Width: 8, Height: 8})).Nodes()).To(HaveLen(1), "fully clipped")
		Expect(table.reads).To(BeZero())

		frame := present(ui.Rect{X: 16, Y: 7, Width: 30, Height: 13})
		Expect(w.router.Focus(table.ID())).To(Succeed())
		table.row = 3
		first := build(frame)
		want := semantics.Node{
			ID: "files", Parent: first.Root(), Role: semantics.RoleTable, Label: "  File list  ",
			Bounds: ui.Rect{X: 16, Y: 9, Width: 30, Height: 11}, Focused: true,
			Actions: semantics.ActionFocus, SelectedRow: 3,
		}
		Expect(first.Children(first.Root())).To(Equal([]ui.ID{want.ID}))
		Expect(first.Children(want.ID)).To(BeEmpty())
		node, ok := first.Node(want.ID)
		Expect(ok).To(BeTrue())
		Expect(node).To(Equal(want))
		Expect(table.reads).To(Equal(1))

		table.row, table.column = 8, 2
		latest := build(frame)
		node, ok = latest.Node(want.ID)
		Expect(ok).To(BeTrue())
		Expect(node).To(And(HaveField("SelectedRow", 8), HaveField("SelectedColumn", 2)))
		node, ok = first.Node(want.ID)
		Expect(ok).To(BeTrue())
		Expect(node).To(Equal(want))
		table.name = ""
		Expect(build(frame).Nodes()).To(HaveLen(1), "the old frame cannot expose an opted-out table")
	})

	It("keeps a visible disabled table queryable but does not read a hidden table with stale bounds", func() {
		p := &fakePlatform{size: testViewport}
		table := &fakeAccessibleTable{testElement: &testElement{id: "files"}, name: "Files", row: 3, column: 2}
		tablesem.Bind(&table.Slot, table.selectionInfo)
		root := &inputParent{testElement: &testElement{id: "root"}, children: []ui.Element{table}}
		root.paint = table.Paint
		w, err := newWindow(p, root)
		Expect(err).NotTo(HaveOccurred())
		Expect(w.router.Focus(table.ID())).To(Succeed())
		ctx := ui.NewPaintContext(ui.Point{})
		ctx.EnableAccessibilityBounds()
		ctx.SetClip(ui.Rect{Width: p.size.Width, Height: p.size.Height})
		root.Paint(ctx)
		frame := w.input.captureAccessibilityFrame(ctx, p.size)

		Expect(w.router.SetDisabled(root.ID(), true)).To(Succeed())
		snapshot, err := w.input.accessibilitySnapshot(&w.router, "Files", frame)
		Expect(err).NotTo(HaveOccurred())
		node, ok := snapshot.Node(table.ID())
		Expect(ok).To(BeTrue())
		Expect(node).To(And(
			HaveField("Disabled", true), HaveField("Focused", false), HaveField("Actions", semantics.Action(0)),
			HaveField("SelectedRow", 3), HaveField("SelectedColumn", 2),
		))
		Expect(table.reads).To(Equal(1))
		root.hidden = true
		snapshot, err = w.input.accessibilitySnapshot(&w.router, "Files", frame)
		Expect(err).NotTo(HaveOccurred())
		Expect(snapshot.Nodes()).To(HaveLen(1))
		Expect(table.reads).To(Equal(1))
	})
})
