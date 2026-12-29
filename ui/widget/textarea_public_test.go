package widget_test

import (
	"strings"
	"unicode/utf8"

	"github.com/metalgrid/weld/ui"
	"github.com/metalgrid/weld/ui/widget"
	ginkgo "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

var _ = ginkgo.Describe("Public TextArea", func() {
	var (
		state   widget.DocumentState
		area    *widget.TextArea
		router  ui.Router
		changes []string
		layout  *ui.LayoutContext
	)

	ginkgo.BeforeEach(func() {
		state, router, changes = widget.DocumentState{}, ui.Router{}, nil
		style := widget.DefaultStyle()
		style.Margin = ui.Edges{Top: 3, Left: 5}
		area = widget.NewTextArea("document", &state, style, func(text string) {
			changes = append(changes, text)
		})
		Expect(router.Register(area)).To(Succeed())
		layout = &ui.LayoutContext{Measure: func(text, _ string, _ float32) (ui.Size, error) {
			return ui.Size{Width: float32(utf8.RuneCountInString(text)) * 8, Height: 16}, nil
		}}
	})

	render := func(size ui.Size, origin ui.Point) *ui.PaintContext {
		ginkgo.GinkgoHelper()
		_, err := area.Layout(layout, ui.Constraints{Min: size, Max: size})
		Expect(err).NotTo(HaveOccurred())
		paint := ui.NewPaintContext(origin)
		area.Paint(paint)
		return paint
	}
	textRuns := func(paint *ui.PaintContext) []ui.PaintCommand {
		var runs []ui.PaintCommand
		for _, cmd := range paint.Commands() {
			if cmd.Type == ui.PaintText && cmd.Text != "" {
				runs = append(runs, cmd)
			}
		}
		return runs
	}
	rowCount := func(runs []ui.PaintCommand) int {
		rows := make(map[float32]bool)
		for _, run := range runs {
			rows[run.Rect.Y] = true
		}
		return len(rows)
	}
	selection := func() [2]int {
		anchor, active := state.Selection()
		return [2]int{anchor, active}
	}
	focus := func() {
		ginkgo.GinkgoHelper()
		Expect(router.Focus(area.ID())).To(Succeed())
	}
	send := func(event ui.Event) {
		ginkgo.GinkgoHelper()
		handled, err := router.Route(event)
		Expect(err).NotTo(HaveOccurred())
		Expect(handled).To(BeTrue(), "event %+v", event)
	}

	ginkgo.It("starts empty and silently resets to valid UTF-8 with LF line endings", func() {
		Expect(state.Text()).To(BeEmpty())
		Expect(selection()).To(Equal([2]int{}))
		Expect(state.CanUndo()).To(BeFalse())
		Expect(state.CanRedo()).To(BeFalse())
		state.SetText("a\r\nb\rc\u0085d\u2028e\u2029f\ng\x00h\xff\n")
		Expect(state.Text()).To(Equal("a\nb\nc\nd\ne\nf\ng\uFFFDh\uFFFD\n"))
		Expect(utf8.ValidString(state.Text())).To(BeTrue())
		Expect(changes).To(BeEmpty())
	})

	ginkgo.It("accepts reversed UTF-8 selections only at entire grapheme boundaries", func() {
		const cluster = "👩🏽‍💻"
		state.SetText("Ae\u0301\n" + cluster + "Z")
		start, end := len("A"), len("Ae\u0301\n"+cluster)
		Expect(state.SetSelection(end, start)).To(Succeed())
		for _, offset := range []int{-1, len("Ae"), len("Ae") + 1, len("Ae\u0301\n👩"), len(state.Text()) + 1} {
			Expect(state.SetSelection(start, offset)).NotTo(Succeed(), "active offset %d", offset)
			Expect(state.SetSelection(offset, start)).NotTo(Succeed(), "anchor offset %d", offset)
			Expect(selection()).To(Equal([2]int{end, start}))
		}
		Expect(changes).To(BeEmpty())
	})

	ginkgo.It("edits across hard lines and notifies once per edit, undo and redo", func() {
		const original = "ab\ncd\nef"
		const replaced = "aX\nYf"
		const withEnter = "aX\nY\nf"
		state.SetText(original)
		Expect(state.SetSelection(len("ab\ncd\ne"), 1)).To(Succeed())
		focus()
		send(ui.Event{Type: ui.EventTextEditing, Text: "候補", EditStart: 1})
		Expect(state.Text()).To(Equal(original))
		Expect(selection()).To(Equal([2]int{len("ab\ncd\ne"), 1}))
		Expect(changes).To(BeEmpty())
		Expect(state.CanUndo()).To(BeFalse())

		send(ui.Event{Type: ui.EventTextInput, Text: "X\r\nY"})
		Expect(state.Text()).To(Equal(replaced))
		Expect(selection()).To(Equal([2]int{len("aX\nY"), len("aX\nY")}))
		Expect(changes).To(Equal([]string{replaced}))
		send(ui.Event{Type: ui.EventKeyDown, Key: "Enter"})
		Expect(state.Text()).To(Equal(withEnter))
		send(ui.Event{Type: ui.EventKeyDown, Key: "Backspace"})
		Expect(state.Text()).To(Equal(replaced))
		Expect(changes).To(Equal([]string{replaced, withEnter, replaced}))

		// Replacing a selection with identical normalized text is not an edit.
		Expect(state.SetSelection(0, len(replaced))).To(Succeed())
		send(ui.Event{Type: ui.EventTextInput, Text: "aX\rYf"})
		Expect(changes).To(HaveLen(3))
		Expect(state.CanUndo()).To(BeTrue())
		Expect(state.Undo()).To(BeTrue())
		Expect(state.Text()).To(Equal(withEnter))
		Expect(state.CanRedo()).To(BeTrue())
		Expect(state.Redo()).To(BeTrue())
		Expect(state.Text()).To(Equal(replaced))
		Expect(changes).To(Equal([]string{replaced, withEnter, replaced, withEnter, replaced}))

		Expect(state.Undo()).To(BeTrue())
		state.SetText(withEnter)
		Expect(state.CanUndo()).To(BeFalse())
		Expect(state.CanRedo()).To(BeFalse())
		Expect(state.Undo()).To(BeFalse())
		Expect(state.Redo()).To(BeFalse())
		Expect(changes).To(HaveLen(6))
	})

	ginkgo.It("keeps only the latest 100 edits in undo history", func() {
		focus()
		for range 101 {
			send(ui.Event{Type: ui.EventTextInput, Text: "x"})
		}
		for range 100 {
			Expect(state.Undo()).To(BeTrue())
		}
		Expect(state.Undo()).To(BeFalse())
		Expect(state.Text()).To(Equal("x"))
		Expect(changes).To(HaveLen(201))
	})

	ginkgo.It("reflows at a new width or wrap setting without changing the document", func() {
		const text = "abcdefghijklmno\nlast"
		state.SetText(text)
		Expect(state.SetSelection(0, 0)).To(Succeed())
		narrow := ui.Size{Width: 75, Height: 240}
		wide := ui.Size{Width: 300, Height: narrow.Height}
		narrowRows := rowCount(textRuns(render(narrow, ui.Point{})))
		Expect(narrowRows).To(BeNumerically(">", 2))
		Expect(rowCount(textRuns(render(wide, ui.Point{})))).To(Equal(2))

		area.SetWrap(false)
		Expect(rowCount(textRuns(render(narrow, ui.Point{})))).To(Equal(2))
		area.SetWrap(true)
		Expect(rowCount(textRuns(render(narrow, ui.Point{})))).To(Equal(narrowRows))
		Expect(state.Text()).To(Equal(text))
		Expect(selection()).To(Equal([2]int{}))
		Expect(changes).To(BeEmpty())
	})

	ginkgo.DescribeTable("bounds visible text work in a large document", func(wrap bool) {
		line := strings.Repeat("界", 2048)
		state.SetText(strings.Repeat(line+"\n", 32) + "the last line")
		Expect(state.SetSelection(0, 0)).To(Succeed())
		area.SetWrap(wrap)
		runs := textRuns(render(ui.Size{Width: 132, Height: 78}, ui.Point{}))
		Expect(runs).NotTo(BeEmpty())
		Expect(len(runs)).To(BeNumerically("<=", 32), "paint should visit only a viewport's worth of runs")
		for _, run := range runs {
			Expect(utf8.ValidString(run.Text)).To(BeTrue())
			Expect(len(run.Text)).To(BeNumerically("<=", 1024), "paint should not submit an entire long line")
			Expect(run.Text).NotTo(ContainSubstring("the last line"))
		}
	},
		ginkgo.Entry("with wrap", true),
		ginkgo.Entry("without wrap", false),
	)

	ginkgo.It("scrolls without editing and reveals a paged caret again", func() {
		text := "first\n" + strings.Repeat("middle\n", 29) + "last"
		state.SetText(text)
		Expect(state.SetSelection(0, 0)).To(Succeed())
		focus()
		size := ui.Size{Width: 140, Height: 80}
		visibleText := func() string {
			ginkgo.GinkgoHelper()
			var words strings.Builder
			for _, run := range textRuns(render(size, ui.Point{})) {
				words.WriteString(run.Text)
			}
			return words.String()
		}
		Expect(visibleText()).To(ContainSubstring("first"))
		send(ui.Event{
			Type: ui.EventMouseWheel, Target: area.ID(), Wheel: ui.Point{Y: -100},
			Pointer: ui.Point{X: size.Width / 2, Y: size.Height / 2},
		})
		Expect(visibleText()).NotTo(ContainSubstring("first"))
		Expect(selection()).To(Equal([2]int{}))

		send(ui.Event{Type: ui.EventKeyDown, Key: "PageDown"})
		anchor, active := state.Selection()
		Expect(anchor).To(Equal(active))
		Expect(active).To(BeNumerically(">", 0))
		Expect(visibleText()).NotTo(ContainSubstring("last"))
		_, ok := render(size, ui.Point{}).TextInputArea(area.ID())
		Expect(ok).To(BeTrue(), "page navigation must reveal the caret")
		Expect(state.Text()).To(Equal(text))
		Expect(changes).To(BeEmpty())
	})

	ginkgo.It("drags a reversed selection across lines using widget-local pointer positions", func() {
		const text = "first\nsecond"
		state.SetText(text)
		runs := textRuns(render(ui.Size{Width: 230, Height: 100}, ui.Point{}))
		Expect(runs).To(HaveLen(2))
		point := func(run ui.PaintCommand) ui.Point {
			return ui.Point{X: run.Rect.X + run.Rect.Width/2, Y: run.Rect.Y + run.Rect.Height/2}
		}
		send(ui.Event{Type: ui.EventPointerDown, Target: area.ID(), Pointer: point(runs[1])})
		send(ui.Event{Type: ui.EventPointerMove, Target: area.ID(), Pointer: point(runs[0])})
		send(ui.Event{Type: ui.EventPointerUp, Target: area.ID(), Pointer: point(runs[0])})
		anchor, active := state.Selection()
		Expect(anchor).To(BeNumerically(">=", len("first\n")))
		Expect(active).To(BeNumerically("<=", len("first")))
		Expect(changes).To(BeEmpty())

		send(ui.Event{Type: ui.EventTextInput, Text: "!"})
		Expect(state.Text()).To(Equal(text[:active] + "!" + text[anchor:]))
		Expect(changes).To(Equal([]string{state.Text()}))
	})

	ginkgo.It("reports the focused caret line in window coordinates without committing preedit", func() {
		const text = "first\nsecond"
		state.SetText(text)
		focus()
		Expect(router.TextInput()).To(Equal(ui.TextInputIntent{Owner: area.ID(), Mode: ui.TextInputText}))
		size := ui.Size{Width: 200, Height: 106}
		origin := ui.Point{X: 37, Y: 59}
		candidate := func(origin ui.Point) ui.TextInputArea {
			ginkgo.GinkgoHelper()
			result, ok := render(size, origin).TextInputArea(area.ID())
			Expect(ok).To(BeTrue())
			Expect(result.Bounds.Width).To(BeNumerically(">", 0))
			Expect(result.Bounds.Height).To(BeNumerically(">", 0))
			Expect(result.Cursor).To(BeNumerically(">=", result.Bounds.X))
			Expect(result.Cursor).To(BeNumerically("<=", result.Bounds.X+result.Bounds.Width))
			return result
		}
		Expect(state.SetSelection(1, 1)).To(Succeed())
		first := candidate(origin)
		local := candidate(ui.Point{})
		Expect(first.Bounds.X - local.Bounds.X).To(BeNumerically("~", origin.X, .01))
		Expect(first.Bounds.Y - local.Bounds.Y).To(BeNumerically("~", origin.Y, .01))
		Expect(first.Cursor - local.Cursor).To(BeNumerically("~", origin.X, .01))

		at := len("first\ns")
		Expect(state.SetSelection(at, at)).To(Succeed())
		send(ui.Event{Type: ui.EventTextEditing, Text: "候補", EditStart: 1})
		second := candidate(origin)
		Expect(second.Bounds.Y).To(BeNumerically(">", first.Bounds.Y))
		Expect(second.Bounds.Y + second.Bounds.Height).To(BeNumerically("<=", origin.Y+size.Height))
		Expect(state.Text()).To(Equal(text))
		Expect(selection()).To(Equal([2]int{at, at}))
		Expect(changes).To(BeEmpty())

		router.Blur()
		_, ok := render(size, origin).TextInputArea(area.ID())
		Expect(ok).To(BeFalse())
	})

	ginkgo.It("does not leak text or candidate bounds outside tiny allocations", func() {
		state.SetText("line one\nline two")
		focus()
		for _, size := range []ui.Size{{}, {Width: 1, Height: 1}} {
			paint := render(size, ui.Point{})
			for _, run := range textRuns(paint) {
				bounds := run.Rect
				left, top, right, bottom := bounds.X, bounds.Y, bounds.X+bounds.Width, bounds.Y+bounds.Height
				if run.Clip != nil {
					clip := *run.Clip
					left, top = max(left, clip.X), max(top, clip.Y)
					right, bottom = min(right, clip.X+clip.Width), min(bottom, clip.Y+clip.Height)
				}
				if right > left && bottom > top {
					Expect(left).To(BeNumerically(">=", 0))
					Expect(top).To(BeNumerically(">=", 0))
					Expect(right).To(BeNumerically("<=", size.Width))
					Expect(bottom).To(BeNumerically("<=", size.Height))
				}
			}
			if candidate, ok := paint.TextInputArea(area.ID()); ok {
				Expect(candidate.Bounds.X).To(BeNumerically(">=", 0))
				Expect(candidate.Bounds.Y).To(BeNumerically(">=", 0))
				Expect(candidate.Bounds.X + candidate.Bounds.Width).To(BeNumerically("<=", size.Width))
				Expect(candidate.Bounds.Y + candidate.Bounds.Height).To(BeNumerically("<=", size.Height))
			}
		}
		Expect(state.Text()).To(Equal("line one\nline two"))
		Expect(changes).To(BeEmpty())
	})
})
