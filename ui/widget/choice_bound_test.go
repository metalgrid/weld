package widget

import (
	"errors"

	"github.com/metalgrid/weld/internal/css"
	"github.com/metalgrid/weld/internal/presentation"
	"github.com/metalgrid/weld/ui"
	"github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

type boundChoiceProbe interface {
	presentation.LayoutTarget
	ui.Element
}

var _ = ginkgo.DescribeTable("keeps scoped choice paint and names on the last successful layout",
	func(newChoice func() (boundChoiceProbe, func())) {
		choice, selectChoice := newChoice()
		bindings, err := presentation.NewSubjects([]presentation.SubjectSpec{{
			Key: "probe", Classes: []string{"probe"}, States: []presentation.State{presentation.Checked | presentation.Selected},
		}}, css.ThemeLight)
		Expect(err).NotTo(HaveOccurred())
		Expect(bindings.Reload([]css.Source{{Name: "probe.css", Text: `
			.probe { width: 18px; height: 18px; padding: 0; color: #123; background-color: #000; }
			.probe:checked:selected { width: 25px; color: #456; background-color: #fff; }
		`}}, nil, nil)).To(Succeed())
		frame, ok := bindings.Snapshot()
		Expect(ok).To(BeTrue())
		unchecked, ok := frame.Lookup("probe", 0)
		Expect(ok).To(BeTrue())
		checked, ok := frame.Lookup("probe", presentation.Checked|presentation.Selected)
		Expect(ok).To(BeTrue())
		style := presentation.LayoutStyle{FixedBorderBox: true, Choice: &presentation.ChoiceLayoutStyle{
			Bindings: [2]presentation.Binding{unchecked, checked}, Caption: "Scoped",
		}}
		box := ui.Size{Width: 140, Height: 28}
		tight := ui.Constraints{Min: box, Max: box}
		Expect(presentation.LayoutBound(choice, nil, tight, style)).To(Equal(box))
		paint := func(label string, color ui.Color) []ui.PaintCommand {
			ginkgo.GinkgoHelper()
			ctx := ui.NewPaintContext(ui.Point{})
			ctx.EnableAccessibilityBounds()
			choice.Paint(ctx)
			bounds, ok := ctx.AccessibilityBounds(choice.ID())
			Expect(ok).To(BeTrue())
			Expect(bounds).To(Equal(ui.Rect{Width: box.Width, Height: box.Height}))
			Expect(ctx.Commands()).To(ContainElement(And(HaveField("Text", label), HaveField("Color", color))))
			if named, ok := choice.(ui.AccessibilityProvider); ok {
				Expect(named.Accessibility().Name).To(Equal(label))
			}
			return ctx.Commands()
		}
		paint("Scoped", ui.Color{R: 0x11, G: 0x22, B: 0x33, A: 255})
		selectChoice()
		ink := ui.Color{R: 0x44, G: 0x55, B: 0x66, A: 255}
		previous := paint("Scoped", ink)
		failure := errors.New("test: choice measurement failed")
		style.Choice.Caption = "Rejected"
		_, err = presentation.LayoutBound(choice, &ui.LayoutContext{Measure: func(string, string, float32) (ui.Size, error) {
			return ui.Size{}, failure
		}}, tight, style)
		Expect(err).To(MatchError(failure))
		Expect(paint("Scoped", ink)).To(Equal(previous))
		Expect(choice.Layout(nil, tight)).To(Equal(box))
		ctx := ui.NewPaintContext(ui.Point{})
		choice.Paint(ctx)
		Expect(ctx.Commands()).To(ContainElement(HaveField("Text", "Original")))
		if named, ok := choice.(ui.AccessibilityProvider); ok {
			Expect(named.Accessibility().Name).To(Equal("Original"))
		}
	},
	ginkgo.Entry("checkbox", func() (boundChoiceProbe, func()) {
		state := NewCheckboxState()
		return NewCheckbox("probe", "Original", state, DefaultStyle(), nil), state.Toggle
	}),
	ginkgo.Entry("radio", func() (boundChoiceProbe, func()) {
		state := NewRadioGroupState()
		return NewRadio("probe", state, "Original", DefaultStyle(), nil), func() { state.Select("probe") }
	}),
	ginkgo.Entry("switch", func() (boundChoiceProbe, func()) {
		state := NewSwitchState()
		return NewSwitch("probe", "Original", state, DefaultStyle(), nil), state.Toggle
	}),
)
