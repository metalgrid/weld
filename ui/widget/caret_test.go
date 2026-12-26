package widget

import (
	"unicode/utf8"

	"github.com/metalgrid/weld/internal/caret"
	"github.com/metalgrid/weld/ui"
	ginkgo "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

type caretPhaseFunc func(string, uint64) bool

func (f caretPhaseFunc) Hidden(owner string, revision uint64) bool { return f(owner, revision) }

var _ = ginkgo.Describe("Editor caret paint", func() {
	layout := &ui.LayoutContext{Measure: func(text, _ string, _ float32) (ui.Size, error) {
		return ui.Size{Width: float32(utf8.RuneCountInString(text) * 10), Height: 20}, nil
	}}
	constraints := ui.Constraints{Max: ui.Size{Width: 200, Height: 200}}
	style := DefaultStyle()
	style.Padding = 3

	ginkgo.It("hides only the caret in child contexts and detaches the phase at frame end", func() {
		state := NewTextState()
		state.SetText("x")
		input := NewInputBox("field", state, style, nil)
		input.SetStateMetadata(ui.StateMetadata{Focus: true})
		Expect(input.HandleEvent(nil, ui.Event{
			Target: input.ID(), Type: ui.EventTextEditing, Text: "候補", EditStart: 0, EditLength: 1,
		})).To(BeTrue())
		Expect(input.Layout(layout, constraints)).Error().NotTo(HaveOccurred())

		root := ui.NewPaintContext(ui.Point{})
		child := root.Child(ui.Point{X: 9, Y: 2})
		input.Paint(child)
		visible := child.Commands()
		Expect(visible).To(HaveLen(6))
		Expect(paintedText(visible)).To(Equal([]string{"x候補"}))
		area, ok := root.TextInputArea(input.ID())
		Expect(ok).To(BeTrue())

		root = ui.NewPaintContext(ui.Point{})
		calls := 0
		var requestedRevision uint64
		caret.Begin(root, string(input.ID()), caretPhaseFunc(func(owner string, revision uint64) bool {
			calls++
			Expect(owner).To(Equal(string(input.ID())))
			requestedRevision = revision
			return true
		}))
		child = root.Child(ui.Point{X: 9, Y: 2})
		input.Paint(child)
		Expect(child.Commands()).To(Equal(visible[:len(visible)-1]))
		hiddenArea, ok := root.TextInputArea(input.ID())
		Expect(ok).To(BeTrue())
		Expect(hiddenArea).To(Equal(area))
		owner, revision := caret.End(root)
		Expect(owner).To(Equal(string(input.ID())))
		Expect(revision).To(Equal(requestedRevision))
		Expect(calls).To(Equal(1))

		input.Paint(child)
		Expect(child.Commands()[len(visible)-1:]).To(Equal(visible))
		Expect(calls).To(Equal(1))
		owner, revision = caret.End(root)
		Expect(owner).To(BeEmpty())
		Expect(revision).To(BeZero())
	})

	ginkgo.It("reports changes from actual edits, composition and focus, not redraws or no-ops", func() {
		state := NewTextState()
		input := NewInputBox("field", state, style, nil)
		focused := ui.StateMetadata{Focus: true}
		input.SetStateMetadata(focused)
		var previous uint64
		phase := caretPhaseFunc(func(_ string, revision uint64) bool { return revision == previous })
		paint := func(reset bool) {
			Expect(input.Layout(layout, constraints)).Error().NotTo(HaveOccurred())
			root := ui.NewPaintContext(ui.Point{})
			caret.Begin(root, string(input.ID()), phase)
			input.Paint(root)
			owner, revision := caret.End(root)
			Expect(owner).To(Equal(string(input.ID())))
			Expect(revision != previous).To(Equal(reset))
			last := root.Commands()[len(root.Commands())-1]
			Expect(last.Type == ui.PaintRect && last.Rect.Width == 1 && last.Rect.Height == 20).To(Equal(reset))
			previous = revision
		}
		event := func(e ui.Event) {
			e.Target = input.ID()
			Expect(input.HandleEvent(nil, e)).To(BeTrue())
		}
		paint(true)
		input.SetStateMetadata(focused)
		paint(false)
		event(ui.Event{Type: ui.EventTextInput, Text: "\n"})
		event(ui.Event{Type: ui.EventKeyDown, Key: "Backspace"})
		paint(false)
		event(ui.Event{Type: ui.EventTextInput, Text: " "})
		Expect(state.Text()).To(Equal(" "))
		paint(true)
		event(ui.Event{Type: ui.EventKeyDown, Key: "Backspace"})
		Expect(state.Text()).To(BeEmpty())
		paint(true)
		state.SetText("x")
		state.Append("y")
		state.Backspace()
		state.SetText("")
		paint(true)
		state.SetText("")
		state.Append("")
		paint(false)
		edit := ui.Event{Type: ui.EventTextEditing, Text: "候", EditStart: 0, EditLength: 0}
		event(edit)
		paint(true)
		event(edit)
		paint(false)
		edit.EditStart = 1
		event(edit)
		paint(true)
		event(ui.Event{Type: ui.EventKeyDown, Key: "Escape"})
		paint(true)
		input.SetStateMetadata(ui.StateMetadata{})
		input.SetStateMetadata(focused)
		paint(true)
	})

	ginkgo.It("does not report custom IME geometry, unmatched owners or a fully clipped caret", func() {
		input := NewInputBox("field", NewTextState(), style, nil)
		input.SetStateMetadata(ui.StateMetadata{Focus: true})
		Expect(input.Layout(layout, constraints)).Error().NotTo(HaveOccurred())
		phase := caretPhaseFunc(func(string, uint64) bool {
			ginkgo.Fail("nonmatching or clipped caret used the phase")
			return true
		})

		root := ui.NewPaintContext(ui.Point{})
		caret.Begin(root, "custom", phase)
		root.ReportTextInputArea(ui.TextInputArea{Owner: "custom", Bounds: ui.Rect{Width: 100, Height: 26}})
		input.Paint(root)
		owner, revision := caret.End(root)
		Expect(owner).To(BeEmpty())
		Expect(revision).To(BeZero())
		Expect(root.Commands()[len(root.Commands())-1].Rect.Width).To(Equal(float32(1)))

		for _, clip := range []ui.Rect{{X: 20, Width: 40, Height: 20}, {X: 200, Width: 20, Height: 20}} {
			root = ui.NewPaintContext(ui.Point{})
			root.SetClip(clip)
			caret.Begin(root, string(input.ID()), phase)
			input.Paint(root)
			owner, revision := caret.End(root)
			Expect(owner).To(BeEmpty())
			Expect(revision).To(BeZero())
			_, hasArea := root.TextInputArea(input.ID())
			Expect(hasArea).To(Equal(clip.X == 20), "the field can intersect the clip even when the caret does not")
		}
	})

	ginkgo.It("tracks edits to masked text even when the visible bullets do not change", func() {
		state := NewTextState()
		state.SetText("secret")
		password := NewPasswordBox("password", state, style, nil)
		password.SetStateMetadata(ui.StateMetadata{Focus: true})
		var previous uint64
		for i, text := range []string{"secret", "hidden", "hidden"} {
			state.SetText(text)
			Expect(password.Layout(layout, constraints)).Error().NotTo(HaveOccurred())
			frame := ui.NewPaintContext(ui.Point{})
			caret.Begin(frame, string(password.ID()), caretPhaseFunc(func(string, uint64) bool { return true }))
			password.Paint(frame)
			owner, revision := caret.End(frame)
			Expect(owner).To(Equal(string(password.ID())))
			Expect(paintedText(frame.Commands())).To(Equal([]string{"••••••"}))
			if i < 2 {
				Expect(revision).To(BeNumerically(">", previous))
			} else {
				Expect(revision).To(Equal(previous))
			}
			previous = revision
		}
	})

	ginkgo.It("reports dropdown search under the shared native owner through either focus route", func() {
		state := NewDropdownState()
		state.SetOpen(true)
		dropdown := NewDropdown("menu", []string{"one", "two"}, state, style, nil, true)
		var router ui.Router
		Expect(router.Register(dropdown)).To(Succeed())
		Expect(router.Register(dropdown.SearchInput())).To(Succeed())
		paintRevision := func() uint64 {
			ginkgo.GinkgoHelper()
			Expect(dropdown.Layout(layout, constraints)).Error().NotTo(HaveOccurred())
			frame := ui.NewPaintContext(ui.Point{})
			caret.Begin(frame, string(dropdown.ID()), caretPhaseFunc(func(string, uint64) bool { return true }))
			dropdown.Paint(frame)
			owner, revision := caret.End(frame)
			Expect(owner).To(Equal(string(dropdown.ID())))
			_, ok := frame.TextInputArea(dropdown.ID())
			Expect(ok).To(BeTrue())
			_, ok = frame.TextInputArea(dropdown.SearchInput().ID())
			Expect(ok).To(BeFalse())
			return revision
		}
		Expect(router.Focus(dropdown.ID())).To(Succeed())
		initial := paintRevision()
		Expect(router.Focus(dropdown.SearchInput().ID())).To(Succeed())
		Expect(paintRevision()).To(Equal(initial), "same native owner")
		state.SetSearchText("t")
		edited := paintRevision()
		Expect(edited).NotTo(Equal(initial))
		router.Blur()
		Expect(router.Focus(dropdown.ID())).To(Succeed())
		restored := paintRevision()
		Expect(restored).NotTo(Equal(edited))
		state.SetOpen(false)
		state.SetOpen(true)
		Expect(paintRevision()).NotTo(Equal(restored))
	})
})
