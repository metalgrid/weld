package widget

import (
	"math"

	"github.com/metalgrid/weld/ui"
	ginkgo "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

var _ = ginkgo.Describe("Checkbox", func() {
	ginkgo.It("toggles and notifies through the router", func() {
		state := NewCheckboxState()
		var changes []bool
		checkbox := NewCheckbox(ui.ID("check"), "Enabled", state, DefaultStyle(), func(checked bool) {
			changes = append(changes, checked)
		})
		router := ui.Router{}
		Expect(router.Register(checkbox)).To(Succeed())

		handled, err := router.Route(ui.Event{Type: ui.EventPointerDown, Target: checkbox.ID()})
		Expect(err).NotTo(HaveOccurred())
		Expect(handled).To(BeTrue())
		handled, err = router.Route(ui.Event{Type: ui.EventPointerUp, Target: checkbox.ID()})
		Expect(err).NotTo(HaveOccurred())
		Expect(handled).To(BeTrue())
		Expect(state.Checked()).To(BeTrue())
		Expect(changes).To(Equal([]bool{true}))
	})

	ginkgo.It("uses typed geometry and paint without changing routing or legacy defaults", func() {
		state := NewCheckboxState()
		var changes []bool
		checkbox := NewCheckbox("check", "Enabled", state, DefaultStyle(), func(checked bool) {
			changes = append(changes, checked)
		})
		var router ui.Router
		Expect(router.Register(checkbox)).To(Succeed())
		constraints := ui.Constraints{Max: ui.Size{Width: 100, Height: 100}}
		context := &ui.LayoutContext{Measure: func(text, _ string, _ float32) (ui.Size, error) {
			Expect(text).To(Equal("Enabled"))
			return ui.Size{Width: 12, Height: 10}, nil
		}}
		Expect(checkbox.Layout(context, constraints)).To(Equal(ui.Size{Width: 52, Height: 32}))
		checkbox.SetInlineStyle("color: invalid")
		Expect(checkbox.Layout(context, constraints)).Error().To(MatchError(ContainSubstring("invalid inline style")))
		sheet, err := ui.ParseStyleSheet(`checkbox { padding: invalid; }`)
		Expect(err).NotTo(HaveOccurred())
		context.StyleSheet = sheet

		style := DefaultStyle()
		style.Padding, style.IndicatorSize, style.ItemGap = 3, 20, 5
		style.FontPath, style.FontSize = "typed", 14
		style.Margin = ui.Edges{Left: 2, Right: 1, Top: 4, Bottom: 2}
		style.Background = &ui.NineTile{Slice: ui.Edges{Top: -1}}
		Expect(checkbox.LayoutResolved(context, constraints, style)).To(Equal(ui.Size{Width: 46, Height: 32}))
		Expect(style.Background.Slice.Top).To(Equal(float32(-1)))
		paint := ui.NewPaintContext(ui.Point{})
		checkbox.Paint(paint)
		clip := ui.Rect{X: 2, Y: 4, Width: 43, Height: 26}
		Expect(paint.Commands()).To(Equal([]ui.PaintCommand{
			{Type: ui.PaintRect, Rect: ui.Rect{X: 5, Y: 7, Width: 20, Height: 20}, Color: style.BackgroundColor, Clip: &clip},
			{Type: ui.PaintText, Rect: ui.Rect{X: 30, Y: 12, Width: 12, Height: 10}, Color: style.TextColor, Text: "Enabled", FontPath: "typed", FontSize: 14, Clip: &clip},
		}))

		down := ui.Event{Type: ui.EventPointerDown, Target: checkbox.ID()}
		up := ui.Event{Type: ui.EventPointerUp, Target: checkbox.ID()}
		space := ui.Event{Type: ui.EventKeyDown, Key: "Space"}
		Expect(router.Route(down)).To(BeTrue())
		Expect(router.Focused()).To(Equal(checkbox.ID()))
		Expect(router.Route(up)).To(BeTrue())
		Expect(state.Checked()).To(BeTrue())
		style.Padding = 5
		style.SelectionColor = ui.Color{G: 200, A: 255}
		Expect(checkbox.LayoutResolved(context, constraints, style)).To(Equal(ui.Size{Width: 50, Height: 36}))
		paint = ui.NewPaintContext(ui.Point{})
		checkbox.Paint(paint)
		Expect(paint.Commands()[0].Color).To(Equal(style.SelectionColor))
		Expect(paint.Commands()[1].Text).To(Equal("x"))
		Expect(router.Route(space)).To(BeTrue())
		Expect(router.SetDisabled(checkbox.ID(), true)).To(Succeed())
		Expect(router.Route(down)).To(BeFalse())
		Expect(router.Route(up)).To(BeFalse())
		space.Target = checkbox.ID()
		Expect(router.Route(space)).To(BeFalse())
		Expect(changes).To(Equal([]bool{true, false}))
		Expect(state.Checked()).To(BeFalse())

		Expect(checkbox.InlineStyle()).To(Equal("color: invalid"))
		context.StyleSheet = nil
		checkbox.SetInlineStyle("padding: 10")
		Expect(checkbox.Layout(context, constraints)).To(Equal(ui.Size{Width: 56, Height: 36}))
		checkbox.SetInlineStyle("")
		Expect(checkbox.Layout(context, constraints)).To(Equal(ui.Size{Width: 52, Height: 32}))
	})

	ginkgo.It("rejects invalid resolved styles and missing state", func() {
		style := DefaultStyle()
		constraints := ui.Constraints{Max: ui.Size{Width: 100, Height: 100}}
		checkbox := NewCheckbox("check", "Enabled", NewCheckboxState(), style, nil)
		style.Padding = -1
		Expect(checkbox.LayoutResolved(nil, constraints, style)).Error().To(MatchError(ContainSubstring("padding must not be negative")))
		style.Padding = float32(math.NaN())
		Expect(checkbox.LayoutResolved(nil, constraints, style)).Error().To(MatchError(ContainSubstring("dimensions must be finite")))
		missing := NewCheckbox("missing", "Enabled", nil, DefaultStyle(), nil)
		Expect(missing.LayoutResolved(nil, constraints, DefaultStyle())).Error().To(MatchError(ContainSubstring("checkbox state is required")))
	})

	ginkgo.It("lays out and paints its indicator", func() {
		checkbox := NewCheckbox(ui.ID("check"), "Enabled", NewCheckboxState(), DefaultStyle(), nil)
		_, err := checkbox.Layout(nil, ui.Constraints{Max: ui.Size{Width: 300, Height: 100}})
		Expect(err).NotTo(HaveOccurred())
		context := ui.NewPaintContext(ui.Point{})
		checkbox.Paint(context)
		Expect(context.Commands()).NotTo(BeEmpty())
	})

	ginkgo.It("clips paint commands to constrained bounds", func() {
		checkbox := NewCheckbox(ui.ID("check"), "Enabled", NewCheckboxState(), DefaultStyle(), nil)
		size, err := checkbox.Layout(nil, ui.Constraints{Max: ui.Size{Width: 100, Height: 5}})
		Expect(err).NotTo(HaveOccurred())
		context := ui.NewPaintContext(ui.Point{})
		checkbox.Paint(context)
		commands := context.Commands()
		Expect(commands).NotTo(BeEmpty())
		for _, command := range commands {
			Expect(command.Clip).NotTo(BeNil())
			Expect(command.Clip.Height).To(BeNumerically("<=", size.Height))
		}
	})
})
