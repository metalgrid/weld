package widget

import (
	"os"

	"github.com/metalgrid/weld/internal/editor"
	"github.com/metalgrid/weld/ui"
	ginkgo "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

var _ = ginkgo.Describe("Widget cursors", func() {
	layout := &ui.LayoutContext{Measure: func(text, _ string, size float32) (ui.Size, error) {
		return ui.Size{Width: float32(len([]rune(text))) * size / 2, Height: size}, nil
	}}
	constraints := ui.Constraints{Max: ui.Size{Width: 400, Height: 300}}
	cursorAt := func(element ui.Element, point ui.Point) ui.Cursor {
		provider, ok := element.(ui.CursorProvider)
		Expect(ok).To(BeTrue(), "%T must provide a cursor", element)
		return provider.CursorAt(point)
	}
	center := func(style Style, rect ui.Rect) ui.Point {
		origin := style.contentOrigin()
		return ui.Point{X: origin.X + rect.X + rect.Width/2, Y: origin.Y + rect.Y + rect.Height/2}
	}

	ginkgo.It("uses a hand only for actionable buttons and defaults to an arrow when disabled", func() {
		style := DefaultStyle()
		style.Margin = ui.Edges{Top: 4, Left: 4}
		button := NewButton("action", "Run", style, func() {})
		display := NewButton("display", "Status", style, nil)
		for _, element := range []ui.Element{button, display} {
			Expect(element.Layout(layout, constraints)).Error().NotTo(HaveOccurred())
		}
		point := ui.Point{X: 10, Y: 10}
		Expect(cursorAt(button, point)).To(Equal(ui.CursorPointer))
		Expect(cursorAt(button, ui.Point{X: 1, Y: 1})).To(Equal(ui.CursorDefault))
		Expect(cursorAt(display, point)).To(Equal(ui.CursorDefault))
		button.SetStateMetadata(ui.StateMetadata{Disabled: true})
		Expect(cursorAt(button, point)).To(Equal(ui.CursorDefault))
	})

	ginkgo.It("uses the editor viewport for both text and password boxes", func() {
		style := DefaultStyle()
		style.Margin = ui.Edges{Top: 5, Left: 5}
		input := NewInputBox("input", NewTextState(), style, nil)
		password := NewPasswordBox("password", NewTextState(), style, nil)
		for _, element := range []ui.Element{input, password} {
			Expect(element.Layout(layout, constraints)).Error().NotTo(HaveOccurred())
		}
		Expect(cursorAt(input, center(input.style, input.viewport))).To(Equal(ui.CursorText))
		Expect(cursorAt(password, center(password.style, password.viewport))).To(Equal(ui.CursorText))
		Expect(cursorAt(password, ui.Point{X: 6, Y: 6})).To(Equal(ui.CursorText))
		Expect(cursorAt(password, ui.Point{})).To(Equal(ui.CursorDefault))
	})

	ginkgo.It("distinguishes dropdown search, options, spacing, and the closed menu", func() {
		style := DefaultStyle()
		style.Margin = ui.Edges{Top: 4, Left: 4}
		state := NewDropdownState()
		state.SetOpen(true)
		dropdown := NewDropdown("select", []string{"Alpha", "Beta"}, state, style, nil, true)
		Expect(dropdown.Layout(layout, constraints)).Error().NotTo(HaveOccurred())
		header := center(dropdown.style, dropdown.headerRect)
		search := center(dropdown.style, dropdown.inputRect)
		option := center(dropdown.style, dropdown.rowRects[0])
		gap := ui.Point{X: dropdown.style.contentOrigin().X + 1, Y: option.Y}
		Expect(cursorAt(dropdown, header)).To(Equal(ui.CursorPointer))
		Expect(cursorAt(dropdown, search)).To(Equal(ui.CursorText))
		Expect(cursorAt(dropdown, option)).To(Equal(ui.CursorPointer))
		Expect(cursorAt(dropdown, gap)).To(Equal(ui.CursorDefault))
		state.SetOpen(false)
		Expect(cursorAt(dropdown, search)).To(Equal(ui.CursorDefault))
		Expect(cursorAt(dropdown, option)).To(Equal(ui.CursorDefault))
	})

	ginkgo.It("reads the current theme and interaction state without laying out again", func() {
		style := DefaultStyle()
		state := NewCheckboxState()
		check := NewCheckbox("check", "Enable", state, style, nil)
		paths := newFileThemePaths(`checkbox { cursor: progress; }
			checkbox:hover { cursor: grab; }
			checkbox:checked:hover:active { cursor: grabbing; }`, "", `checkbox:checked:hover:active { cursor: auto; }`)
		theme, err := paths.load(check)
		Expect(err).NotTo(HaveOccurred())
		Expect(check.Layout(layout, constraints)).Error().NotTo(HaveOccurred())
		point := ui.Point{X: 10, Y: 10}
		// A stationary hit after layout is already over the control, even
		// when the router has received no motion event.
		Expect(cursorAt(check, point)).To(Equal(ui.CursorGrab))
		check.SetStateMetadata(ui.StateMetadata{Disabled: true})
		Expect(cursorAt(check, point)).To(Equal(ui.CursorDefault))
		check.SetStateMetadata(ui.StateMetadata{Hover: true})
		Expect(cursorAt(check, point)).To(Equal(ui.CursorGrab))
		check.SetStateMetadata(ui.StateMetadata{Hover: true, Active: true})
		state.SetChecked(true)
		Expect(cursorAt(check, point)).To(Equal(ui.CursorGrabbing))
		Expect(theme.SetDark(true)).To(Succeed())
		Expect(cursorAt(check, point)).To(Equal(ui.CursorPointer))
		Expect(os.WriteFile(paths.dark, []byte(`checkbox:checked:hover:active { cursor: not-allowed; }`), 0o600)).To(Succeed())
		Expect(theme.Reload()).To(Succeed())
		Expect(cursorAt(check, point)).To(Equal(ui.CursorNotAllowed))
	})

	ginkgo.It("lets a live dropdown part override the host, including resetting to auto", func() {
		state := NewDropdownState()
		state.SetOpen(true)
		dropdown := NewDropdown("select", []string{"Alpha", "Beta"}, state, DefaultStyle(), nil, true)
		paths := newFileThemePaths(`dropdown { cursor: grab; }
			dropdown::part(option) { cursor: ew-resize; }
			dropdown::part(selection) { cursor: ns-resize; }
			dropdown:hover:focus::part(search) { cursor: auto; }`, "", "")
		Expect(paths.load(dropdown)).Error().NotTo(HaveOccurred())
		Expect(dropdown.Layout(layout, constraints)).Error().NotTo(HaveOccurred())
		search := center(dropdown.style, dropdown.inputRect)
		first := center(dropdown.style, dropdown.rowRects[0])
		second := center(dropdown.style, dropdown.rowRects[1])
		Expect(cursorAt(dropdown, search)).To(Equal(ui.CursorGrab))
		Expect(cursorAt(dropdown, first)).To(Equal(ui.CursorNSResize))
		Expect(cursorAt(dropdown, second)).To(Equal(ui.CursorEWResize))
		state.setActive(1)
		dropdown.SetStateMetadata(ui.StateMetadata{Hover: true, Focus: true})
		Expect(cursorAt(dropdown, search)).To(Equal(ui.CursorText))
		Expect(cursorAt(dropdown, first)).To(Equal(ui.CursorEWResize))
		Expect(cursorAt(dropdown, second)).To(Equal(ui.CursorNSResize))
	})

	ginkgo.It("uses visible list and tree rows, not their surrounding padding or clipped area", func() {
		style := DefaultStyle()
		style.Margin = ui.Edges{Top: 4, Left: 4}
		short := ui.Constraints{Max: ui.Size{Width: 150, Height: 20}}
		list := NewList("list", []string{"First", "Second"}, NewListState(), style, nil)
		tree := NewTree("tree", &TreeNode{ID: "root", Label: "Root"}, NewTreeState(), style, nil)
		for _, element := range []ui.Element{list, tree} {
			Expect(element.Layout(layout, short)).Error().NotTo(HaveOccurred())
			Expect(cursorAt(element, ui.Point{X: 20, Y: 15})).To(Equal(ui.CursorPointer))
			Expect(cursorAt(element, ui.Point{X: 5, Y: 15})).To(Equal(ui.CursorDefault))
			Expect(cursorAt(element, ui.Point{X: 20, Y: 26})).To(Equal(ui.CursorDefault))
		}
	})

	ginkgo.It("uses the live slider thumb position and switch checked geometry", func() {
		style := DefaultStyle()
		sliderState := NewSliderState()
		slider := NewSlider("slider", sliderState, 0, 100, 1, style, nil)
		switchState := NewSwitchState()
		toggle := NewSwitch("switch", "On", switchState, style, nil)
		paths := newFileThemePaths(`slider::part(thumb), switch::part(thumb) { cursor: grab; }
			slider::part(range) { cursor: ew-resize; }`, "", "")
		Expect(paths.load(slider, toggle)).Error().NotTo(HaveOccurred())
		Expect(slider.Layout(layout, constraints)).Error().NotTo(HaveOccurred())
		Expect(toggle.Layout(layout, constraints)).Error().NotTo(HaveOccurred())
		left := center(slider.style, slider.thumbAt(0))
		right := center(slider.style, slider.thumbAt(slider.track.Width))
		Expect(cursorAt(slider, left)).To(Equal(ui.CursorGrab))
		Expect(cursorAt(slider, right)).To(Equal(ui.CursorPointer))
		sliderState.SetValue(100)
		Expect(cursorAt(slider, right)).To(Equal(ui.CursorGrab))
		Expect(cursorAt(slider, center(slider.style, slider.track))).To(Equal(ui.CursorEWResize))

		_, offThumb := toggle.trackAndThumb(false)
		_, onThumb := toggle.trackAndThumb(true)
		Expect(cursorAt(toggle, center(toggle.style, offThumb))).To(Equal(ui.CursorGrab))
		switchState.SetChecked(true)
		Expect(cursorAt(toggle, center(toggle.style, offThumb))).To(Equal(ui.CursorPointer))
		Expect(cursorAt(toggle, center(toggle.style, onThumb))).To(Equal(ui.CursorGrab))
	})

	ginkgo.DescribeTable("keeps the original thumb cursor while dragging over another control", func(end ui.EventType, finalValue float32) {
		state := NewSliderState()
		state.SetValue(50)
		resetOnDown := true
		slider := NewSlider("slider", state, 0, 100, 1, DefaultStyle(), func(float32) {
			if resetOnDown {
				resetOnDown = false
				state.SetValue(0)
			}
		})
		clicked := false
		button := NewButton("button", "Run", DefaultStyle(), func() { clicked = true })
		paths := newFileThemePaths(`slider::part(thumb) { cursor: ew-resize; }`, "", "")
		Expect(paths.load(slider)).Error().NotTo(HaveOccurred())
		Expect(slider.Layout(layout, constraints)).Error().NotTo(HaveOccurred())
		var router ui.Router
		Expect(router.Register(slider)).To(Succeed())
		Expect(router.Register(button)).To(Succeed())
		press := center(slider.style, slider.thumbAt(slider.track.Width/2))
		press.X += slider.thumbAt(0).Width / 4
		Expect(cursorAt(slider, press)).To(Equal(ui.CursorEWResize))
		Expect(router.Route(ui.Event{Type: ui.EventPointerDown, Target: slider.ID(), Pointer: press})).To(BeTrue())
		Expect(state.Value()).To(BeZero())
		Expect(cursorAt(slider, press)).NotTo(Equal(ui.CursorEWResize))
		Expect(ui.Cursor(editor.CapturedCursor(&router))).To(Equal(ui.CursorEWResize))

		overButton := ui.Point{X: slider.style.contentOrigin().X + slider.track.X + .75*slider.track.Width, Y: 100}
		Expect(router.Route(ui.Event{Type: ui.EventPointerMove, Target: button.ID(), Pointer: overButton})).To(BeTrue())
		Expect(state.Value()).To(Equal(float32(75)))
		Expect(ui.Cursor(editor.CapturedCursor(&router))).To(Equal(ui.CursorEWResize))
		Expect(button.StateMetadata().Hover).To(BeFalse())
		overButton.X += slider.track.Width
		Expect(router.Route(ui.Event{Type: end, Target: button.ID(), Pointer: overButton})).To(BeTrue())
		Expect(state.Value()).To(Equal(finalValue))
		Expect(editor.CapturedCursor(&router)).To(BeZero())
		Expect(slider.dragging).To(BeFalse())
		if end == ui.EventPointerCancel {
			Expect(router.Route(ui.Event{Type: ui.EventPointerUp, Target: button.ID(), Pointer: overButton})).To(BeFalse())
		}
		Expect(clicked).To(BeFalse())
		Expect(router.Route(ui.Event{Type: ui.EventPointerMove, Target: button.ID(), Pointer: overButton})).Error().NotTo(HaveOccurred())
		Expect(button.StateMetadata().Hover).To(BeTrue())
	},
		ginkgo.Entry("until release", ui.EventPointerUp, float32(100)),
		ginkgo.Entry("until cancellation", ui.EventPointerCancel, float32(75)),
	)

	ginkgo.It("keeps display-only regions inert by default and allows explicit named part cursors", func() {
		style := DefaultStyle()
		table := NewDataTable("sample", []string{"Heading"}, [][]string{{"Data"}}, style)
		progress := NewProgressBar("progress", .5, style)
		paths := newFileThemePaths(`data-table::part(header) { cursor: text; }
			progress-bar::part(range) { cursor: progress; }`, "", "")
		Expect(paths.load(table, progress)).Error().NotTo(HaveOccurred())
		Expect(table.Layout(layout, constraints)).Error().NotTo(HaveOccurred())
		Expect(progress.Layout(layout, constraints)).Error().NotTo(HaveOccurred())
		padding := table.style.Padding
		Expect(cursorAt(table, ui.Point{X: padding + 1, Y: padding + 1})).To(Equal(ui.CursorText))
		Expect(cursorAt(table, ui.Point{X: padding + 1, Y: padding + table.headerHeight + 1})).To(Equal(ui.CursorDefault))
		fill := progress.paint.rangeBox()
		fill.Width *= progress.Value()
		Expect(cursorAt(progress, center(progress.paint.style, fill))).To(Equal(ui.CursorProgress))
		Expect(cursorAt(progress, ui.Point{X: 1, Y: 1})).To(Equal(ui.CursorDefault))
	})

	ginkgo.It("uses the same panel-local coordinates as Tabs pointer routing", func() {
		style := DefaultStyle()
		style.Margin = ui.Edges{Top: 6, Left: 8}
		input := NewInputBox("editor", NewTextState(), style, nil)
		tabs := NewTabs("tabs", []TabItem{{ID: "edit", Label: "Edit", Content: input}}, NewTabState(), style, nil)
		Expect(tabs.Layout(layout, constraints)).Error().NotTo(HaveOccurred())
		point := center(input.style, input.viewport)
		origin := tabs.style.contentOrigin()
		point.X += origin.X + tabs.contentRect.X
		point.Y += origin.Y + tabs.contentRect.Y
		Expect(cursorAt(tabs, point)).To(Equal(ui.CursorText))
		Expect(cursorAt(tabs, center(tabs.style, tabs.tabRects[0]))).To(Equal(ui.CursorPointer))
		Expect(cursorAt(tabs, ui.Point{X: origin.X, Y: origin.Y})).To(Equal(ui.CursorDefault))
		tabs.SetStateMetadata(ui.StateMetadata{Disabled: true})
		Expect(cursorAt(tabs, point)).To(Equal(ui.CursorDefault))
	})
})
