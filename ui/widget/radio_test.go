package widget

import (
	"errors"

	"github.com/metalgrid/weld/ui"
	ginkgo "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

var _ = ginkgo.Describe("Radio", func() {
	ginkgo.It("uses typed indicator and label styles without replacing selection or the file theme", func() {
		state := NewRadioGroupState()
		var selections []ui.ID
		radio := NewRadio("one", state, "One", DefaultStyle(), func(id ui.ID) { selections = append(selections, id) })
		var router ui.Router
		Expect(router.Register(radio)).To(Succeed())
		constraints := ui.Constraints{Max: ui.Size{Width: 100, Height: 100}}
		context := &ui.LayoutContext{Measure: func(text, _ string, _ float32) (ui.Size, error) {
			Expect(text).To(Equal("One"))
			return ui.Size{Width: 12, Height: 10}, nil
		}}
		paths := newFileThemePaths("", `radio { padding: 4px; }`, "")
		theme, err := paths.load(radio)
		Expect(err).NotTo(HaveOccurred())
		style := DefaultStyle()
		style.Padding, style.IndicatorSize, style.ItemGap = 3, 20, 5
		style.TextColor = ui.Color{B: 190, A: 255}
		style.SelectionColor = ui.Color{G: 200, A: 255}
		Expect(radio.LayoutResolved(context, constraints, style)).To(Equal(ui.Size{Width: 43, Height: 26}))
		paint := ui.NewPaintContext(ui.Point{})
		radio.Paint(paint)
		Expect(paint.Commands()[0].Text).To(Equal("○"))
		Expect(paint.Commands()[0].Color).To(Equal(style.TextColor))
		Expect(paint.Commands()[1].Rect).To(Equal(ui.Rect{X: 28, Y: 8, Width: 12, Height: 10}))

		down := ui.Event{Type: ui.EventPointerDown, Target: radio.ID()}
		up := ui.Event{Type: ui.EventPointerUp, Target: radio.ID()}
		space := ui.Event{Type: ui.EventKeyDown, Key: "Space", Target: radio.ID()}
		Expect(router.Route(down)).To(BeTrue())
		Expect(router.Route(up)).To(BeTrue())
		Expect(router.Focused()).To(Equal(radio.ID()))
		paint = ui.NewPaintContext(ui.Point{})
		radio.Paint(paint)
		Expect(paint.Commands()[0].Text).To(Equal("●"))
		Expect(paint.Commands()[0].Color).To(Equal(style.SelectionColor))
		Expect(router.Route(space)).To(BeTrue())
		Expect(router.SetDisabled(radio.ID(), true)).To(Succeed())
		Expect(router.Route(down)).To(BeFalse())
		Expect(router.Route(up)).To(BeFalse())
		Expect(router.Route(space)).To(BeFalse())
		Expect(selections).To(Equal([]ui.ID{"one", "one"}))
		Expect(state.Selected()).To(Equal(ui.ID("one")))
		writeThemeCSS(paths.light, `radio { color: invalid; }`)
		Expect(theme.Reload()).To(MatchError(ContainSubstring("color")))
		Expect(radio.Layout(context, constraints)).To(Equal(ui.Size{Width: 44, Height: 24}))
	})
})

var _ = ginkgo.Describe("RadioGroup", func() {
	ginkgo.It("applies typed styles to nested rows and preserves selection when their geometry changes", func() {
		state := NewRadioGroupState()
		var selections []ui.ID
		group := NewRadioGroup("group", []RadioOption{{ID: "one", Label: "One"}, {ID: "two", Label: "Two"}},
			state, DefaultStyle(), func(id ui.ID) { selections = append(selections, id) })
		var router ui.Router
		Expect(router.Register(group)).To(Succeed())
		Expect(router.Register(group.radios[1])).To(Succeed())
		constraints := ui.Constraints{Max: ui.Size{Width: 100, Height: 100}}
		context := &ui.LayoutContext{Measure: func(_, _ string, _ float32) (ui.Size, error) {
			return ui.Size{Width: 12, Height: 10}, nil
		}}
		paths := newFileThemePaths("", `radio { padding: 4px; }`, "")
		// With the group unbound, ordinary layout respects the options' own bindings.
		theme, err := paths.load(group.radios[0], group.radios[1])
		Expect(err).NotTo(HaveOccurred())
		style := DefaultStyle()
		style.Padding, style.IndicatorSize, style.ItemGap = 3, 20, 5
		style.FontPath, style.FontSize = "typed", 14
		style.Margin = ui.Edges{Left: 2, Right: 1, Top: 4, Bottom: 2}
		style.Gradient = &ui.Gradient{From: style.BackgroundColor, To: style.TextColor, Direction: ui.GradientToBottom}
		gradient := *style.Gradient
		Expect(group.LayoutResolved(context, constraints, style)).To(Equal(ui.Size{Width: 52, Height: 64}))
		style.Gradient.From = ui.Color{R: 220, A: 255}
		paint := ui.NewPaintContext(ui.Point{})
		group.Paint(paint)
		Expect(paint.Commands()[0].Gradient).To(Equal(gradient))
		Expect(paint.Commands()[0].Rect).To(Equal(ui.Rect{X: 2, Y: 4, Width: 49, Height: 58}))
		Expect(paintedText(paint.Commands())).To(Equal([]string{"○", "One", "○", "Two"}))
		Expect(paint.Commands()[3].Rect).To(Equal(ui.Rect{X: 8, Y: 36, Width: 20, Height: 20}))
		Expect(paint.Commands()[4].FontPath).To(Equal("typed"))
		Expect(paint.Commands()[4].FontSize).To(Equal(float32(14)))

		rowTwo := ui.Point{X: 20, Y: 40}
		down := ui.Event{Type: ui.EventPointerDown, Target: group.ID(), Pointer: rowTwo}
		up := ui.Event{Type: ui.EventPointerUp, Target: group.ID(), Pointer: rowTwo}
		Expect(router.SetDisabled("two", true)).To(Succeed())
		Expect(router.Route(down)).To(BeFalse())
		Expect(router.Route(up)).To(BeFalse())
		Expect(selections).To(BeEmpty())
		Expect(router.SetDisabled("two", false)).To(Succeed())
		Expect(router.Route(down)).To(BeTrue())
		Expect(router.Route(up)).To(BeTrue())
		Expect(router.Focused()).To(Equal(group.ID()))
		Expect(state.Selected()).To(Equal(ui.ID("two")))

		style.Padding = 5
		Expect(group.LayoutResolved(context, constraints, style)).To(Equal(ui.Size{Width: 60, Height: 76}))
		paint = ui.NewPaintContext(ui.Point{})
		group.Paint(paint)
		Expect(paint.Commands()[0].Gradient).To(Equal(*style.Gradient))
		Expect(paintedText(paint.Commands())).To(Equal([]string{"○", "One", "●", "Two"}))
		Expect(router.Route(ui.Event{Type: ui.EventKeyDown, Key: "ArrowUp"})).To(BeTrue())
		Expect(state.Selected()).To(Equal(ui.ID("one")))
		Expect(router.SetDisabled(group.ID(), true)).To(Succeed())
		Expect(router.Route(ui.Event{Type: ui.EventKeyDown, Key: "ArrowDown", Target: group.ID()})).To(BeFalse())
		Expect(selections).To(Equal([]ui.ID{"two", "one"}))

		writeThemeCSS(paths.light, `radio#two { font-size: invalid; }`)
		Expect(theme.Reload()).To(MatchError(ContainSubstring("font-size")))
		Expect(group.Layout(context, constraints)).To(Equal(ui.Size{Width: 60, Height: 64}))

		measure := context.Measure
		failure := errors.New("test second radio measurement failure")
		context.Measure = func(text, path string, size float32) (ui.Size, error) {
			if text == "Two" {
				return ui.Size{}, failure
			}
			return measure(text, path, size)
		}
		Expect(group.Layout(context, constraints)).Error().To(MatchError(And(
			ContainSubstring(`layout radio group "group"`),
			ContainSubstring(failure.Error()),
		)))
	})

	ginkgo.It("selects an option and paints the group", func() {
		state := NewRadioGroupState()
		var selected ui.ID
		group := NewRadioGroup(ui.ID("group"), []RadioOption{
			{ID: ui.ID("one"), Label: "One"},
			{ID: ui.ID("two"), Label: "Two"},
		}, state, DefaultStyle(), func(id ui.ID) { selected = id })
		router := ui.Router{}
		Expect(router.Register(group)).To(Succeed())
		_, err := group.Layout(nil, ui.Constraints{Max: ui.Size{Width: 400, Height: 200}})
		Expect(err).NotTo(HaveOccurred())
		context := ui.NewPaintContext(ui.Point{})
		group.Paint(context)
		Expect(context.Commands()).NotTo(BeEmpty())

		origin := group.style.contentOrigin()
		point := func(index int) ui.Point {
			row := group.rowRects[index]
			return ui.Point{X: origin.X + row.X + row.Width/2, Y: origin.Y + row.Y + row.Height/2}
		}
		down := ui.Event{Type: ui.EventPointerDown, Target: group.ID(), Pointer: point(0)}
		Expect(router.Route(down)).To(BeTrue())
		Expect(router.Route(ui.Event{Type: ui.EventPointerUp, Target: group.ID(), Pointer: point(1)})).To(BeFalse())
		Expect(selected).To(BeEmpty())
		Expect(state.Selected()).To(BeEmpty())

		Expect(router.Route(down)).To(BeTrue())
		Expect(router.Route(ui.Event{Type: ui.EventPointerUp, Target: group.ID(), Pointer: point(0)})).To(BeTrue())
		Expect(selected).To(Equal(ui.ID("one")))
		Expect(state.Selected()).To(Equal(ui.ID("one")))
	})
})
