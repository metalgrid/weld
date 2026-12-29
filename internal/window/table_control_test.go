package window

import (
	"fmt"
	"github.com/metalgrid/weld/internal/sdl3"
	"github.com/metalgrid/weld/internal/semantics"
	"github.com/metalgrid/weld/ui"
	"github.com/metalgrid/weld/ui/widget"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	"slices"
)

type tableSource []ui.ID

func (m tableSource) RowCount() int                { return len(m) }
func (m tableSource) RowID(i int) ui.ID            { return m[i] }
func (m tableSource) IndexOf(id ui.ID) (int, bool) { i := slices.Index(m, id); return i, i >= 0 }
func (m tableSource) CellText(i, col int) string   { return "private value" }

var _ = Describe("Table selection snapshot", func() {
	It("resets the native session when a table replaces a composing draft", func() {
		p := &replaceRootPlatform{size: testViewport, focus: true, shapeErr: ui.ErrTextShapeUnsupported}
		rows := tableSource{"a", "b"}
		table := widget.NewTable("table", []widget.TableColumn{{ID: "name", Title: "Name", Editable: true}}, rows, widget.DefaultStyle(), widget.TableOptions{Commit: func(widget.TableCell, string) error { return nil }})
		w, err := newWindow(p, ui.NewSpaced(table, ui.Edges{}, ui.Edges{}))
		Expect(err).NotTo(HaveOccurred())
		Expect(w.router.Focus(table.ID())).To(Succeed())
		Expect(table.BeginEdit(widget.TableCell{Row: "a", Column: "name"})).To(Succeed())
		Expect(w.syncTextInput()).To(Succeed())
		Expect(w.route(ui.Event{Type: ui.EventTextEditing, Text: "候"})).To(Succeed())
		Expect(table.BeginEdit(widget.TableCell{Row: "b", Column: "name"})).To(Succeed())
		Expect(w.syncTextInput()).To(Succeed())
		intent := ui.TextInputIntent{Owner: table.ID(), Mode: ui.TextInputText}
		Expect(p.intentChanges).To(Equal([]ui.TextInputIntent{intent, {}, intent}))
		Expect(w.preeditOwner).To(BeEmpty())
	})
	It("does not commit when a resize hides the draft before drawing", func() {
		p := &fakePlatform{size: ui.Size{Width: 260, Height: 220}, focus: true, shapeErr: ui.ErrTextShapeUnsupported}
		committed := false
		table := widget.NewTable("table", []widget.TableColumn{{ID: "name", Title: "Name", Editable: true}}, tableSource{"a"}, widget.DefaultStyle(), widget.TableOptions{Commit: func(widget.TableCell, string) error { committed = true; return nil }})
		w, err := newWindow(p, table)
		Expect(err).NotTo(HaveOccurred())
		Expect(w.router.Focus(table.ID())).To(Succeed())
		Expect(table.BeginEdit(widget.TableCell{Row: "a", Column: "name"})).To(Succeed())
		Expect(w.draw(p.size)).To(BeTrue())
		p.size.Height = 5
		Expect(w.routeNative(sdl3.EventResult{GeometryChanged: true})).To(Succeed())
		Expect(w.routeNative(sdl3.EventResult{Event: ui.Event{Type: ui.EventKeyDown, Key: "Enter"}})).To(Succeed())
		Expect(committed).To(BeFalse())
		Expect(w.router.TextInput()).To(BeZero())
	})
	It("retains a single named object without publishing the draft or stable keys", func() {
		p := &fakePlatform{size: ui.Size{Width: 260, Height: 220}, focus: true, shapeErr: ui.ErrTextShapeUnsupported}
		rows := tableSource{"private a", "private b"}
		table := widget.NewTable("table", []widget.TableColumn{{ID: "private column", Title: "private header", Editable: true}}, rows, widget.DefaultStyle(), widget.TableOptions{AccessibilityName: "Inventory", Commit: func(widget.TableCell, string) error { return nil }})
		w, err := newWindow(p, ui.NewSpaced(table, ui.Edges{}, ui.Edges{}))
		Expect(err).NotTo(HaveOccurred())
		Expect(w.router.Focus(table.ID())).To(Succeed())
		Expect(table.BeginEdit(widget.TableCell{Row: rows[1], Column: "private column"})).To(Succeed())
		Expect(w.route(ui.Event{Type: ui.EventTextInput, Text: "private draft"})).To(Succeed())
		snapshot := func() semantics.Node {
			w.invalidate()
			Expect(w.layout(p.size)).To(Succeed())
			ctx := ui.NewPaintContext(ui.Point{})
			ctx.EnableAccessibilityBounds()
			w.root.Paint(ctx)
			frame := w.input.captureAccessibilityFrame(ctx, p.size)
			s, err := w.input.accessibilitySnapshot(&w.router, "Catalog", frame)
			Expect(err).NotTo(HaveOccurred())
			node, ok := s.Node("table")
			Expect(ok).To(BeTrue())
			Expect(node.Role).To(Equal(semantics.RoleTable))
			Expect(node.Label).To(Equal("Inventory"))
			Expect(node.Actions).To(Equal(semantics.ActionFocus))
			Expect(fmt.Sprint(s.Nodes())).NotTo(ContainSubstring("private"))
			return node
		}
		original := snapshot()
		Expect(original.SelectedRow).To(Equal(2))
		Expect(original.SelectedColumn).To(Equal(1))
		slices.Reverse(rows)
		Expect(table.Refresh()).To(Succeed())
		Expect(snapshot().SelectedRow).To(Equal(1))
		Expect(original.SelectedRow).To(Equal(2))
	})
})
