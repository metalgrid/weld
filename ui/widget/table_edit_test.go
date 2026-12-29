package widget

import (
	"errors"
	"slices"
	"strings"
	"testing/fstest"
	"unicode/utf8"

	"github.com/metalgrid/weld/internal/editor"
	"github.com/metalgrid/weld/internal/ime"
	"github.com/metalgrid/weld/ui"
	ginkgo "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

type tableEditModel struct {
	ids        []ui.ID
	values     [][2]string
	countReads int
}

func (m *tableEditModel) RowCount() int {
	m.countReads++
	return len(m.ids)
}

func (m *tableEditModel) RowID(index int) ui.ID { return m.ids[index] }

func (m *tableEditModel) IndexOf(id ui.ID) (int, bool) {
	index := slices.Index(m.ids, id)
	return index, index >= 0
}

func (m *tableEditModel) CellText(row, column int) string { return m.values[row][column] }

var _ = ginkgo.Describe("Interactive table editing", func() {
	const tableID ui.ID = "records"
	cell := TableCell{Row: "a", Column: "value"}
	var table *Table
	var model *tableEditModel
	var router ui.Router
	var commitError error
	var commitCalls, selectionCalls int
	var enabled bool

	layout := func(width, height float32) {
		ginkgo.GinkgoHelper()
		ctx := &ui.LayoutContext{Measure: func(text, _ string, size float32) (ui.Size, error) {
			return ui.Size{Width: float32(utf8.RuneCountInString(text)) * size / 2, Height: size}, nil
		}}
		size := ui.Size{Width: width, Height: height}
		Expect(table.Layout(ctx, ui.Constraints{Min: size, Max: size})).Error().NotTo(HaveOccurred())
	}

	ginkgo.BeforeEach(func() {
		model = &tableEditModel{ids: []ui.ID{"a", "b"}, values: [][2]string{{"before", "label"}, {"second", "label"}}}
		commitError, commitCalls, selectionCalls, enabled = nil, 0, 0, true
		style := DefaultStyle()
		style.Margin = ui.Edges{Left: 7, Top: 5}
		table = NewTable(tableID, []TableColumn{
			{ID: "value", Title: "Value", Width: 240, Editable: true},
			{ID: "label", Title: "Label", Width: 100},
		}, model, style, TableOptions{
			RowEnabled: func(id ui.ID) bool { return enabled && id != "b" },
			OnSelect:   func(TableCell) { selectionCalls++ },
			Commit: func(target TableCell, value string) error {
				Expect(target).To(Equal(cell))
				commitCalls++
				if commitError != nil {
					return commitError
				}
				model.values[0][0] = value
				return nil
			},
		})
		router = ui.Router{}
		Expect(router.Register(table)).To(Succeed())
		Expect(router.Focus(tableID)).To(Succeed())
	})

	ginkgo.DescribeTable("refuses cells without an enabled editable body value", func(target TableCell, message string) {
		Expect(table.BeginEdit(target)).To(MatchError(ContainSubstring(message)))
		Expect(router.TextInput()).To(BeZero())
		Expect(commitCalls).To(BeZero())
	},
		ginkgo.Entry("header", TableCell{Column: "value"}, "body cell"),
		ginkgo.Entry("whole row", TableCell{Row: "a"}, "not editable"),
		ginkgo.Entry("read-only column", TableCell{Row: "a", Column: "label"}, "not editable"),
		ginkgo.Entry("missing column", TableCell{Row: "a", Column: "missing"}, "not editable"),
		ginkgo.Entry("disabled row", TableCell{Row: "b", Column: "value"}, "disabled"),
		ginkgo.Entry("missing row", TableCell{Row: "missing", Column: "value"}, "not found"),
	)

	ginkgo.It("refuses edits without a commit callback or a single-line starting value", func() {
		commit := table.options.Commit
		table.options.Commit = nil
		Expect(table.BeginEdit(cell)).To(MatchError(ContainSubstring("commit callback")))
		table.options.Commit = commit
		model.values[0][0] = "old\nvalue"
		Expect(table.BeginEdit(cell)).To(MatchError(ContainSubstring("single-line UTF-8")))
		Expect(router.TextInput()).To(BeZero())
	})

	ginkgo.It("leaves Enter to the IME until preedit finishes, then commits and refreshes", func() {
		Expect(table.BeginEdit(cell)).To(Succeed())
		Expect(table.Selected()).To(Equal(cell))
		Expect(selectionCalls).To(BeZero())
		Expect(router.Focused()).To(Equal(tableID))
		Expect(router.TextInput()).To(Equal(ui.TextInputIntent{Owner: tableID, Mode: ui.TextInputText}))
		Expect(router.Route(ui.Event{Type: ui.EventTextEditing, Text: "候"})).To(BeTrue())
		Expect(router.Route(ui.Event{Type: ui.EventKeyDown, Key: "Enter"})).To(BeTrue())
		Expect(table.CommitEdit()).To(MatchError(ContainSubstring("composing")))
		Expect(commitCalls).To(BeZero())
		Expect(router.Route(ui.Event{Type: ui.EventTextInput, Text: "\n確定"})).To(BeTrue())
		Expect(model.values[0][0]).To(Equal("before"))
		rowCountBefore := model.countReads
		Expect(router.Route(ui.Event{Type: ui.EventKeyDown, Key: "Enter"})).To(BeTrue())
		Expect(model.values[0][0]).To(Equal("before確定"))
		Expect(commitCalls).To(Equal(1))
		Expect(model.countReads).To(BeNumerically(">", rowCountBefore))
		Expect(router.TextInput()).To(BeZero())
		Expect(router.Focused()).To(Equal(tableID))
	})

	ginkgo.It("does not commit the edit on a repeated Enter press", func() {
		layout(400, 140)
		Expect(table.Select(cell)).To(Succeed())
		Expect(router.Route(ui.Event{Type: ui.EventKeyDown, Key: "Enter"})).To(BeTrue())
		editor.SetKeys(&router, editor.Modifiers{Repeat: true})
		Expect(router.Route(ui.Event{Type: ui.EventKeyDown, Key: "Enter"})).To(BeTrue())
		Expect(commitCalls).To(BeZero())
		Expect(router.TextInput().Owner).To(Equal(tableID))
	})
	ginkgo.It("rejects draft replacement during a commit", func() {
		table.options.RowEnabled = nil
		table.options.Commit = func(TableCell, string) error {
			Expect(table.BeginEdit(TableCell{"b", "value"})).To(HaveOccurred())
			Expect(table.CommitEdit()).To(HaveOccurred())
			return nil
		}
		Expect(table.BeginEdit(cell)).To(Succeed())
		Expect(table.CommitEdit()).To(Succeed())
	})
	ginkgo.It("keeps the active editor visible through a narrow resize", func() {
		table.columns[1].Editable = true
		layout(400, 200)
		Expect(table.BeginEdit(TableCell{"a", "label"})).To(Succeed())
		layout(140, 110)
		paint := ui.NewPaintContext(ui.Point{})
		table.Paint(paint)
		_, ok := paint.TextInputArea(tableID)
		Expect(ok).To(BeTrue())
	})
	ginkgo.It("cancels the draft when the resized body disappears", func() {
		layout(400, 200)
		Expect(table.BeginEdit(cell)).To(Succeed())
		layout(140, 12)
		Expect(router.TextInput()).To(BeZero())
		Expect(table.CommitEdit()).To(HaveOccurred())
		Expect(commitCalls).To(BeZero())
	})
	ginkgo.It("uses the table's clipboard ownership for single-line editing", func() {
		Expect(table.BeginEdit(cell)).To(Succeed())
		clipboard := &clipboardFake{text: "pasted\nnot pasted"}
		ctx := &ui.EventContext{}
		editor.SetKeys(ctx, editor.Modifiers{Ctrl: true, Clipboard: clipboard, Current: func(id string) bool { return id == string(tableID) }})
		for _, key := range []ui.Key{"A", "V"} {
			Expect(table.editEvent(ctx, ui.Event{Type: ui.EventKeyDown, Target: tableID, Key: key})).To(BeTrue())
		}
		Expect(table.CommitEdit()).To(Succeed())
		Expect(model.values[0][0]).To(Equal("pasted"))
	})

	ginkgo.It("routes pointer selection using the editor's cell origin", func() {
		Expect(table.BeginEdit(cell)).To(Succeed())
		layout(400, 140)
		origin := table.frame.style.contentOrigin()
		rect, view := table.frame.editorRect, table.edit.input.viewport
		point := ui.Point{X: origin.X + rect.X + view.X + 8, Y: origin.Y + rect.Y + view.Y + 1}
		Expect(router.Route(ui.Event{Type: ui.EventPointerDown, Target: tableID, Pointer: point})).To(BeTrue())
		point.X += 16
		Expect(router.Route(ui.Event{Type: ui.EventPointerMove, Target: tableID, Pointer: point})).To(BeTrue())
		Expect(router.Route(ui.Event{Type: ui.EventPointerUp, Target: tableID, Pointer: point})).To(BeTrue())
		anchor, active := table.edit.input.state.Selection()
		Expect([]int{anchor, active}).To(Equal([]int{1, 3}))
		Expect(selectionCalls).To(BeZero())
	})

	ginkgo.It("does not overwrite a stale value or commit to a disabled row", func() {
		Expect(table.BeginEdit(cell)).To(Succeed())
		Expect(router.Route(ui.Event{Type: ui.EventTextInput, Text: "!"})).To(BeTrue())
		model.values[0][0] = "changed elsewhere"
		Expect(table.CommitEdit()).To(MatchError(ContainSubstring("changed since editing began")))
		Expect(table.edit.input.state.Text()).To(Equal("before!"))
		enabled = false
		Expect(table.CommitEdit()).To(MatchError(ContainSubstring("disabled")))
		Expect(commitCalls).To(BeZero())
		Expect(model.values[0][0]).To(Equal("changed elsewhere"))
	})

	ginkgo.It("retains a rejected draft, clips and styles its error, and commits a retry", func() {
		files := fstest.MapFS{
			"base.css": {Data: []byte(`
				data-table::part(editor) { color: #123456; background-color: #223344; }
				data-table::part(error) { color: #ff7654; background-color: #654321; }
			`)},
			"light.css": {}, "dark.css": {},
		}
		Expect(LoadThemeFS(files, "base.css", "light.css", "dark.css", table)).Error().NotTo(HaveOccurred())
		Expect(table.BeginEdit(cell)).To(Succeed())
		Expect(router.Route(ui.Event{Type: ui.EventTextInput, Text: "!"})).To(BeTrue())
		commitError = errors.New("rejected\n" + strings.Repeat("界", 500) + "\x00")
		Expect(table.CommitEdit()).To(MatchError(commitError))
		Expect(table.edit.message).NotTo(ContainSubstring("\n"))
		Expect(utf8.ValidString(table.edit.message)).To(BeTrue())
		Expect(len(table.edit.message)).To(BeNumerically("<=", virtualCaptionMaxBytes))
		Expect(table.edit.input.state.Text()).To(Equal("before!"))
		layout(220, 100)
		paint := ui.NewPaintContext(ui.Point{})
		table.Paint(paint)
		commands := paint.Commands()
		i := slices.IndexFunc(commands, func(c ui.PaintCommand) bool {
			return c.Type == ui.PaintText && strings.HasPrefix(c.Text, "rejected")
		})
		Expect(i).To(BeNumerically(">=", 0))
		Expect(commands[i].Color).To(Equal(ui.Color{R: 0xff, G: 0x76, B: 0x54, A: 0xff}))
		Expect(commands[i].RenderClip()).NotTo(BeNil())
		Expect(commands).To(ContainElement(And(HaveField("Text", "before!"), HaveField("Color", ui.Color{R: 0x12, G: 0x34, B: 0x56, A: 0xff}))))
		area, ok := paint.TextInputArea(tableID)
		Expect(ok).To(BeTrue())
		origin := table.frame.style.contentOrigin()
		Expect(area.Bounds.Y).To(BeNumerically(">=", origin.Y+table.frame.body.Y))
		Expect(area.Bounds.X + area.Bounds.Width).To(BeNumerically("<=", origin.X+table.frame.body.X+table.frame.body.Width))
		Expect(area.Bounds.Width).To(BeNumerically("<", table.ColumnWidth(cell.Column)))
		commitError = nil
		Expect(table.CommitEdit()).To(Succeed())
		Expect(model.values[0][0]).To(Equal("before!"))
		Expect(commitCalls).To(Equal(2))
	})

	ginkgo.DescribeTable("discards a draft without calling the commit callback", func(cancel func(*Table, *ui.Router)) {
		Expect(table.BeginEdit(cell)).To(Succeed())
		Expect(router.Route(ui.Event{Type: ui.EventTextInput, Text: " discarded"})).To(BeTrue())
		cancel(table, &router)
		Expect(router.TextInput()).To(BeZero())
		Expect(table.CommitEdit()).To(MatchError(ContainSubstring("no active edit")))
		Expect(model.values[0][0]).To(Equal("before"))
		Expect(commitCalls).To(BeZero())
	},
		ginkgo.Entry("Escape during preedit", func(_ *Table, r *ui.Router) {
			Expect(r.Route(ui.Event{Type: ui.EventTextEditing, Text: "候"})).To(BeTrue())
			Expect(r.Route(ui.Event{Type: ui.EventKeyDown, Key: "Escape"})).To(BeTrue())
			Expect(ime.Canceled(r, string(tableID))).To(BeTrue())
		}),
		ginkgo.Entry("blur", func(_ *Table, r *ui.Router) { r.Blur() }),
		ginkgo.Entry("disable", func(table *Table, _ *ui.Router) {
			table.SetStateMetadata(ui.StateMetadata{Focus: true, Disabled: true})
		}),
		ginkgo.Entry("refresh", func(table *Table, _ *ui.Router) { Expect(table.Refresh()).To(Succeed()) }),
		ginkgo.Entry("selection change", func(table *Table, _ *ui.Router) {
			Expect(table.Select(TableCell{Row: "a", Column: "label"})).To(Succeed())
		}),
	)
})
