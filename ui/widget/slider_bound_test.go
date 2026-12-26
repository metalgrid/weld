package widget

import (
	"github.com/metalgrid/weld/internal/css"
	"github.com/metalgrid/weld/internal/presentation"
	"github.com/metalgrid/weld/ui"
	ginkgo "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

var _ = ginkgo.Describe("Slider scoped layout", func() {
	ginkgo.It("uses a binding for one layout and restores defaults after a fixed-box failure", func() {
		state := NewSliderState()
		state.SetValue(50)
		slider := NewSlider("level", state, 0, 100, 1, DefaultStyle(), nil)
		bindings, err := presentation.NewSparseSubjectsWithValidator([]presentation.SubjectSpec{{
			Key: "probe", Classes: []string{"probe"}, OptionalParts: presentation.SliderParts[:], OmitDecorations: true,
		}}, css.ThemeLight, nil)
		Expect(err).NotTo(HaveOccurred())
		Expect(bindings.Reload([]css.Source{{Name: "probe.css", Text: `
			.probe { width: 100px; height: 40px; padding: 0; background-color: #123; }
			.probe::part(track) { height: 6px; background-color: #234; }
			.probe::part(range) { color: #345; background-color: #456; }
			.probe::part(thumb) { width: 12px; height: 14px; background-color: #567; }
		`}}, nil, []css.Source{{Name: "dark.css", Text: `.probe { margin: 1px; }`}})).To(Succeed())
		frame, ok := bindings.Snapshot()
		Expect(ok).To(BeTrue())
		binding, ok := frame.Lookup("probe", 0)
		Expect(ok).To(BeTrue())

		box := ui.Size{Width: 100, Height: 40}
		tight := ui.Constraints{Min: box, Max: box}
		room := ui.Constraints{Max: ui.Size{Width: 250, Height: 100}}
		scoped := presentation.LayoutStyle{Binding: binding, FixedBorderBox: true}
		Expect(presentation.LayoutBound(slider, nil, tight, scoped)).To(Equal(box))
		commands := hostPaintCommands(slider)
		Expect(commands).To(ContainElements(
			And(HaveField("Type", ui.PaintRect), HaveField("Color", ui.Color{R: 0x55, G: 0x66, B: 0x77, A: 255})),
			And(HaveField("Type", ui.PaintGradient), HaveField("Gradient.From", ui.Color{R: 0x33, G: 0x44, B: 0x55, A: 255})),
		))

		// A scoped layout does not attach the widget or change its defaults.
		Expect(slider.Layout(nil, room)).To(Equal(ui.Size{Width: 160, Height: 32}))
		fallback := hostPaintCommands(slider)
		Expect(fallback).NotTo(Equal(commands))

		Expect(bindings.SwitchTheme(css.ThemeDark)).To(Succeed())
		frame, _ = bindings.Snapshot()
		binding, ok = frame.Lookup("probe", 0)
		Expect(ok).To(BeTrue())
		scoped.Binding = binding
		_, err = presentation.LayoutBound(slider, nil, tight, scoped)
		Expect(err).To(MatchError(ContainSubstring("fixed border box does not support nonzero margin")))
		Expect(slider.Layout(nil, room)).To(Equal(ui.Size{Width: 160, Height: 32}))
		Expect(hostPaintCommands(slider)).To(Equal(fallback))
	})

	ginkgo.It("rejects an outward host shadow in a fixed border box", func() {
		slider := NewSlider("level", NewSliderState(), 0, 100, 1, DefaultStyle(), nil)
		bindings, err := presentation.NewSubjects([]presentation.SubjectSpec{{Key: "probe", Classes: []string{"probe"}}}, css.ThemeLight)
		Expect(err).NotTo(HaveOccurred())
		Expect(bindings.Reload([]css.Source{{Name: "probe.css", Text: `.probe { shadow: 2px 0 0 0 #123; }`}}, nil, nil)).To(Succeed())
		frame, ok := bindings.Snapshot()
		Expect(ok).To(BeTrue())
		binding, ok := frame.Lookup("probe", 0)
		Expect(ok).To(BeTrue())
		box := ui.Size{Width: 100, Height: 40}
		_, err = presentation.LayoutBound(slider, nil, ui.Constraints{Min: box, Max: box}, presentation.LayoutStyle{
			Binding: binding, FixedBorderBox: true,
		})
		Expect(err).To(MatchError(ContainSubstring("fixed border box does not support nonzero margin or outward host shadow")))
	})
})
