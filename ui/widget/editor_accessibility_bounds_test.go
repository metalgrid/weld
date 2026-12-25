package widget

import (
	"github.com/metalgrid/weld/ui"
	ginkgo "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

var _ = ginkgo.Describe("Editor accessibility bounds", func() {
	ginkgo.DescribeTable("reports the full border box even when unfocused", func(newEditor func(*TextState, Style) ui.Element) {
		style := DefaultStyle()
		style.Margin = ui.Edges{Left: 3, Top: 4, Right: 5, Bottom: 6}
		state := NewTextState()
		state.SetText("private field contents")
		editor := newEditor(state, style)
		allocated := ui.Size{Width: 50, Height: 30}
		Expect(editor.Layout(nil, ui.Constraints{Min: allocated, Max: allocated})).To(Equal(allocated))

		origin := ui.Point{X: 10, Y: 20}
		frame := ui.NewPaintContext(origin)
		frame.EnableAccessibilityBounds()
		editor.Paint(frame)
		box, ok := frame.AccessibilityBounds(editor.ID())
		Expect(ok).To(BeTrue())
		Expect(box).To(Equal(ui.Rect{X: 13, Y: 24, Width: 42, Height: 20}))
		_, ok = frame.TextInputArea(editor.ID())
		Expect(ok).To(BeFalse())

		untracked := ui.NewPaintContext(origin)
		editor.Paint(untracked)
		Expect(frame.Commands()).To(Equal(untracked.Commands()))
	},
		ginkgo.Entry("InputBox", func(state *TextState, style Style) ui.Element {
			return NewInputBox("field", state, style, nil)
		}),
		ginkgo.Entry("PasswordBox", func(state *TextState, style Style) ui.Element {
			return NewPasswordBox("password", state, style, nil)
		}),
	)

	ginkgo.It("does not report an editor in an unselected tab panel", func() {
		state := NewTabState()
		field := NewInputBox("field", NewTextState(), DefaultStyle(), nil)
		tabs := NewTabs("tabs", []TabItem{
			{ID: "editor", Label: "Editor", Content: field},
			{ID: "other", Label: "Other"},
		}, state, DefaultStyle(), nil)
		constraints := ui.Constraints{Max: ui.Size{Width: 200, Height: 200}}
		Expect(tabs.Layout(nil, constraints)).Error().NotTo(HaveOccurred())
		visible := ui.NewPaintContext(ui.Point{})
		visible.EnableAccessibilityBounds()
		tabs.Paint(visible)
		_, ok := visible.AccessibilityBounds(field.ID())
		Expect(ok).To(BeTrue())

		state.Select("other")
		Expect(tabs.Layout(nil, constraints)).Error().NotTo(HaveOccurred())
		hidden := ui.NewPaintContext(ui.Point{})
		hidden.EnableAccessibilityBounds()
		tabs.Paint(hidden)
		_, ok = hidden.AccessibilityBounds(field.ID())
		Expect(ok).To(BeFalse())
		_, ok = visible.AccessibilityBounds(field.ID())
		Expect(ok).To(BeTrue())
	})

	ginkgo.It("reports open Dropdown search under the editor's ID and omits it when closed", func() {
		state := NewDropdownState()
		state.SetOpen(true)
		dropdown := NewDropdown("dropdown", []string{"One"}, state, DefaultStyle(), nil, true)
		search := dropdown.SearchInput()
		var router ui.Router
		Expect(router.Register(dropdown)).To(Succeed())
		Expect(router.Register(search)).To(Succeed())
		Expect(router.Focus(search.ID())).To(Succeed())
		constraints := ui.Constraints{Max: ui.Size{Width: 200, Height: 200}}
		Expect(dropdown.Layout(nil, constraints)).Error().NotTo(HaveOccurred())

		open := ui.NewPaintContext(ui.Point{X: 15, Y: 25})
		open.EnableAccessibilityBounds()
		dropdown.Paint(open)
		box, ok := open.AccessibilityBounds(search.ID())
		Expect(ok).To(BeTrue())
		area, ok := open.TextInputArea(dropdown.ID())
		Expect(ok).To(BeTrue())
		Expect(box).To(Equal(area.Bounds))
		_, ok = open.AccessibilityBounds(dropdown.ID())
		Expect(ok).To(BeFalse())

		state.SetOpen(false)
		Expect(dropdown.Layout(nil, constraints)).Error().NotTo(HaveOccurred())
		closed := ui.NewPaintContext(ui.Point{})
		closed.EnableAccessibilityBounds()
		dropdown.Paint(closed)
		_, ok = closed.AccessibilityBounds(search.ID())
		Expect(ok).To(BeFalse())
	})
})
