package widget

import (
	"github.com/metalgrid/weld/internal/editor"
	"github.com/metalgrid/weld/ui"
	ginkgo "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

var _ = ginkgo.Describe("Editor event selection", func() {
	layoutEditor := func(element ui.Element) {
		context := &ui.LayoutContext{Measure: func(text, _ string, _ float32) (ui.Size, error) {
			return ui.Size{Width: float32(len(text)) * 10, Height: 16}, nil
		}}
		Expect(element.Layout(context, ui.Constraints{Max: ui.Size{Width: 400, Height: 400}})).Error().NotTo(HaveOccurred())
	}

	ginkgo.It("collapses reversed ranges and edits whole graphemes without a router", func() {
		state := NewTextState()
		state.SetText("a👩🏽‍💻b")
		var changes []string
		box := NewInputBox("field", state, DefaultStyle(), func(text string) { changes = append(changes, text) })
		box.SetStateMetadata(ui.StateMetadata{Focus: true})
		key := func(key ui.Key) {
			Expect(box.HandleEvent(nil, ui.Event{Type: ui.EventKeyDown, Target: box.ID(), Key: key})).To(BeTrue())
		}
		Expect(state.SetSelection(len(state.Text()), 1)).To(Succeed())
		key("ArrowLeft")
		anchor, active := state.Selection()
		Expect([]int{anchor, active}).To(Equal([]int{1, 1}))
		key("Delete")
		Expect(state.Text()).To(Equal("ab"))
		key("End")
		key("Backspace")
		Expect(state.Text()).To(Equal("a"))
		key("Home")
		anchor, active = state.Selection()
		Expect([]int{anchor, active}).To(Equal([]int{0, 0}))
		Expect(changes).To(Equal([]string{"ab", "a"}))
	})

	ginkgo.It("preserves the selection during composition and replaces it on commit", func() {
		state := NewTextState()
		state.SetText("abcde")
		Expect(state.SetSelection(4, 1)).To(Succeed())
		var changes []string
		box := NewInputBox("field", state, DefaultStyle(), func(text string) { changes = append(changes, text) })
		box.SetStateMetadata(ui.StateMetadata{Focus: true})
		send := func(event ui.Event) {
			event.Target = box.ID()
			Expect(box.HandleEvent(nil, event)).To(BeTrue())
		}
		send(ui.Event{Type: ui.EventTextEditing, Text: "候"})
		for _, key := range []ui.Key{"Backspace", "Delete", "Home", "End", "ArrowLeft", "ArrowRight", "Escape"} {
			send(ui.Event{Type: ui.EventKeyDown, Key: key})
		}
		anchor, active := state.Selection()
		Expect(anchor).To(Equal(4))
		Expect(active).To(Equal(1))
		Expect(box.preedit).To(BeZero())
		Expect(changes).To(BeEmpty())
		send(ui.Event{Type: ui.EventTextEditing, Text: "変"})
		send(ui.Event{Type: ui.EventTextInput, Text: "\n確定\t"})
		Expect(changes).To(Equal([]string{"a確定e"}))
		anchor, active = state.Selection()
		Expect([]int{anchor, active}).To(Equal([]int{len("a確定"), len("a確定")}))
	})

	ginkgo.It("keeps password range edits private and ignores empty filtered commits", func() {
		state := NewTextState()
		state.SetText("abc")
		Expect(state.SetSelection(0, 3)).To(Succeed())
		var changes []string
		box := NewPasswordBox("password", state, DefaultStyle(), func(text string) { changes = append(changes, text) })
		box.SetStateMetadata(ui.StateMetadata{Focus: true})
		Expect(box.HandleEvent(nil, ui.Event{Type: ui.EventTextEditing, Target: box.ID(), Text: "hidden"})).To(BeFalse())
		Expect(box.HandleEvent(nil, ui.Event{Type: ui.EventTextInput, Target: box.ID(), Text: "\n\x7f"})).To(BeTrue())
		anchor, active := state.Selection()
		Expect([]int{anchor, active}).To(Equal([]int{0, 3}))
		Expect(box.HandleEvent(nil, ui.Event{Type: ui.EventTextInput, Target: box.ID(), Text: "abc"})).To(BeTrue())
		anchor, active = state.Selection()
		Expect([]int{anchor, active}).To(Equal([]int{3, 3}))
		Expect(changes).To(BeEmpty())
	})

	ginkgo.DescribeTable("ends an abandoned pointer selection without losing the range", func(interrupt func(*InputBox)) {
		state := NewTextState()
		state.SetText("abcd")
		box := NewInputBox("field", state, DefaultStyle(), nil)
		box.SetStateMetadata(ui.StateMetadata{Focus: true})
		layoutEditor(box)
		send := func(kind ui.EventType, x float32) bool {
			return box.HandleEvent(nil, ui.Event{Type: kind, Target: box.ID(), Pointer: ui.Point{X: x}})
		}
		Expect(send(ui.EventPointerDown, box.style.Padding+10)).To(BeTrue())
		Expect(send(ui.EventPointerMove, box.style.Padding+30)).To(BeTrue())
		interrupt(box)
		box.SetStateMetadata(ui.StateMetadata{Focus: true})
		send(ui.EventPointerMove, -100)
		send(ui.EventPointerUp, 1000)
		anchor, active := state.Selection()
		Expect(anchor).To(Equal(1))
		Expect(active).To(Equal(3))
	},
		ginkgo.Entry("after blur", func(box *InputBox) { box.SetStateMetadata(ui.StateMetadata{}) }),
		ginkgo.Entry("after disable", func(box *InputBox) { box.SetStateMetadata(ui.StateMetadata{Focus: true, Disabled: true}) }),
		ginkgo.Entry("after composition starts and ends", func(box *InputBox) {
			for _, text := range []string{"候", ""} {
				Expect(box.HandleEvent(nil, ui.Event{Type: ui.EventTextEditing, Target: box.ID(), Text: text})).To(BeTrue())
			}
		}),
		ginkgo.Entry("after cancellation", func(box *InputBox) {
			box.HandleEvent(nil, ui.Event{Type: ui.EventPointerCancel, Target: box.ID()})
		}),
	)

	ginkgo.It("drops text selection capture when IME composition interrupts the drag", func() {
		state := NewTextState()
		state.SetText("abcd")
		box := NewInputBox("field", state, DefaultStyle(), nil)
		button := NewButton("button", "Run", DefaultStyle(), nil)
		layoutEditor(box)
		var router ui.Router
		Expect(router.Register(box)).To(Succeed())
		Expect(router.Register(button)).To(Succeed())
		origin := box.style.contentOrigin()
		point := ui.Point{X: origin.X + box.viewport.X + 10, Y: origin.Y + box.viewport.Y + 1}
		Expect(router.Route(ui.Event{Type: ui.EventPointerDown, Target: box.ID(), Pointer: point})).To(BeTrue())
		point.X += 20
		Expect(router.Route(ui.Event{Type: ui.EventPointerMove, Target: button.ID(), Pointer: point})).To(BeTrue())
		Expect(ui.Cursor(editor.CapturedCursor(&router))).To(Equal(ui.CursorText))
		Expect(router.Route(ui.Event{Type: ui.EventTextEditing, Text: "候"})).To(BeTrue())
		Expect(editor.CapturedCursor(&router)).To(BeZero())
		Expect(box.StateMetadata().Active).To(BeFalse())
		Expect(router.Route(ui.Event{Type: ui.EventPointerUp, Target: button.ID()})).To(BeFalse())
		Expect(box.preedit.text).To(Equal("候"))
		Expect(router.Focused()).To(Equal(box.ID()))
		anchor, active := state.Selection()
		Expect([]int{anchor, active}).To(Equal([]int{1, 3}))
	})

	ginkgo.DescribeTable("drops search capture on Escape without activating a stale release", func(nested bool) {
		state := NewDropdownState()
		dropdown := NewDropdown("menu", []string{"abcd", "abacus"}, state, DefaultStyle(), nil, true)
		var router ui.Router
		Expect(router.Register(dropdown)).To(Succeed())
		Expect(router.Focus(dropdown.ID())).To(Succeed())
		Expect(router.Route(ui.Event{Type: ui.EventKeyDown, Key: "Enter"})).To(BeTrue())
		layoutEditor(dropdown)
		target := dropdown.ID()
		origin := dropdown.style.contentOrigin()
		point := ui.Point{X: origin.X + dropdown.inputRect.X + 10, Y: origin.Y + dropdown.inputRect.Y + 1}
		if nested {
			Expect(router.Register(dropdown.input)).To(Succeed())
			target = dropdown.input.ID()
			point = ui.Point{X: 10, Y: 1}
		}
		Expect(router.Route(ui.Event{Type: ui.EventPointerDown, Target: target, Pointer: point})).To(BeTrue())
		Expect(router.Focused()).To(Equal(target))
		Expect(ui.Cursor(editor.CapturedCursor(&router))).To(Equal(ui.CursorText))
		Expect(router.Route(ui.Event{Type: ui.EventTextEditing, Text: "候"})).To(BeTrue())
		Expect(dropdown.input.currentPreedit().text).To(Equal("候"))
		Expect(router.Route(ui.Event{Type: ui.EventKeyDown, Key: "Escape"})).To(BeTrue())
		Expect(state.Open()).To(BeFalse())
		Expect(dropdown.input.currentPreedit()).To(BeZero())
		Expect(router.Focused()).To(Equal(dropdown.ID()))
		Expect(router.TextInput()).To(BeZero())
		Expect(editor.CapturedCursor(&router)).To(BeZero())
		Expect(dropdown.input.pressTarget).To(BeEmpty())

		header := ui.Point{
			X: origin.X + dropdown.headerRect.X + dropdown.headerRect.Width/2,
			Y: origin.Y + dropdown.headerRect.Y + dropdown.headerRect.Height/2,
		}
		Expect(router.Route(ui.Event{Type: ui.EventPointerUp, Target: dropdown.ID(), Pointer: header})).To(BeFalse())
		Expect(state.Open()).To(BeFalse())
		Expect(router.Route(ui.Event{Type: ui.EventPointerDown, Target: dropdown.ID(), Pointer: header})).To(BeTrue())
		Expect(router.Route(ui.Event{Type: ui.EventPointerUp, Target: dropdown.ID(), Pointer: header})).To(BeTrue())
		Expect(state.Open()).To(BeTrue())
	},
		ginkgo.Entry("through the parent", false),
		ginkgo.Entry("through the nested input", true),
	)

	ginkgo.It("does not revive a captured search press when external state closes and reopens the menu", func() {
		state := NewDropdownState()
		state.SetOpen(true)
		dropdown := NewDropdown("menu", []string{"abcd"}, state, DefaultStyle(), nil, true)
		layoutEditor(dropdown)
		var router ui.Router
		Expect(router.Register(dropdown)).To(Succeed())
		origin := dropdown.style.contentOrigin()
		point := ui.Point{X: origin.X + dropdown.inputRect.X + 10, Y: origin.Y + dropdown.inputRect.Y + 1}
		Expect(router.Route(ui.Event{Type: ui.EventPointerDown, Target: dropdown.ID(), Pointer: point})).To(BeTrue())
		Expect(ui.Cursor(editor.CapturedCursor(&router))).To(Equal(ui.CursorText))
		state.SetOpen(false)
		state.SetOpen(true)
		Expect(editor.CapturedCursor(&router)).To(BeZero())
		row := dropdown.rowRects[0]
		point = ui.Point{X: origin.X + row.X + 1, Y: origin.Y + row.Y + 1}
		Expect(router.Route(ui.Event{Type: ui.EventPointerUp, Target: dropdown.ID(), Pointer: point})).To(BeFalse())
		Expect(state.Open()).To(BeTrue())
		Expect(state.Selected()).To(Equal(-1))
	})

	ginkgo.DescribeTable("uses search-local coordinates and never selects a row on search release", func(nested bool) {
		state := NewDropdownState()
		state.SetOpen(true)
		state.SetSearchText("abcd")
		style := DefaultStyle()
		style.Margin = ui.Edges{Left: 21, Top: 7}
		dropdown := NewDropdown("menu", []string{"abcd", "abacus"}, state, style, nil, true)
		var target ui.Element = dropdown
		if nested {
			target = dropdown.input
		}
		target.(ui.StateMetadataSetter).SetStateMetadata(ui.StateMetadata{Focus: true})
		layoutEditor(dropdown)
		origin := dropdown.style.contentOrigin()
		inputOrigin := ui.Point{X: origin.X + dropdown.inputRect.X, Y: origin.Y + dropdown.inputRect.Y}
		if nested {
			inputOrigin = ui.Point{}
		}
		send := func(event ui.Event) {
			event.Target = target.ID()
			Expect(target.HandleEvent(nil, event)).To(BeTrue())
		}
		x := inputOrigin.X + dropdown.input.style.Padding
		send(ui.Event{Type: ui.EventPointerDown, Pointer: ui.Point{X: x + 10, Y: inputOrigin.Y + 1}})
		send(ui.Event{Type: ui.EventPointerMove, Pointer: ui.Point{X: x + 30, Y: inputOrigin.Y + 1}})
		row := dropdown.rowRects[0]
		releaseY := origin.Y + row.Y + 1
		if nested {
			releaseY -= origin.Y + dropdown.inputRect.Y
		}
		send(ui.Event{Type: ui.EventPointerUp, Pointer: ui.Point{X: x + 30, Y: releaseY}})
		Expect(state.Open()).To(BeTrue())
		Expect(state.Selected()).To(Equal(-1))
		anchor, active := state.search.Selection()
		Expect(anchor).To(Equal(1))
		Expect(active).To(Equal(3))
		send(ui.Event{Type: ui.EventTextInput, Text: "X"})
		Expect(state.SearchText()).To(Equal("aXd"))
		send(ui.Event{Type: ui.EventKeyDown, Key: "Home"})
		send(ui.Event{Type: ui.EventKeyDown, Key: "Delete"})
		Expect(state.SearchText()).To(Equal("Xd"))
	},
		ginkgo.Entry("through the parent", false),
		ginkgo.Entry("through the nested input", true),
	)
})
