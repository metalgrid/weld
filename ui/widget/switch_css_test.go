package widget

import (
	"errors"
	"strings"
	"unicode/utf8"

	"github.com/metalgrid/weld/ui"
	ginkgo "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

var _ = ginkgo.Describe("Decorated file-themed Switch", func() {
	const sizing = `.pill { width: 32px; height: 14px; min-height: 24px; padding: 1px; gap: 3px; }
		.pill::part(mark) { padding: 2px; background-color: #444; }`
	var control *Switch
	var state *SwitchState
	var measure *ui.LayoutContext
	var limits ui.Constraints
	ginkgo.BeforeEach(func() {
		state = NewSwitchState()
		control = NewSwitch("notify", "Sync files", state, DefaultStyle(), nil)
		control.SetStyleClasses("pill")
		measure = &ui.LayoutContext{Measure: func(text, _ string, _ float32) (ui.Size, error) {
			return ui.Size{Width: 7 * float32(utf8.RuneCountInString(text)), Height: 10}, nil
		}}
		limits = ui.Constraints{Max: ui.Size{Width: 200, Height: 160}}
	})

	ginkgo.It("fits and clips its caption after shrinking the track and thumb to the row", func() {
		_, err := newFileThemePaths(sizing, "", "").load(control)
		Expect(err).NotTo(HaveOccurred())
		Expect(control.Layout(measure, limits)).To(Equal(ui.Size{Width: 107, Height: 24}))

		limits.Max = ui.Size{Width: 59, Height: 12}
		Expect(control.Layout(measure, limits)).To(Equal(limits.Max))
		root := ui.NewPaintContext(ui.Point{})
		viewport := ui.Rect{X: 6.5, Y: 7.25, Width: 55, Height: 8}
		root.SetClip(viewport)
		child := root.Child(ui.Point{X: 5.375, Y: 6.75})
		control.Paint(child)
		commands := child.Commands()
		Expect(commands).To(HaveLen(3))
		Expect(commands[0].Rect).To(Equal(ui.Rect{X: 6.375, Y: 7.75, Width: 32, Height: 10}))
		Expect(commands[1].Rect).To(Equal(ui.Rect{X: 8.375, Y: 9.75, Width: 6, Height: 6}))
		Expect(commands[0].Clip).To(HaveValue(Equal(viewport)))
		Expect(commands[1].Clip).To(HaveValue(Equal(viewport)))
		Expect(commands[2].Text).To(Equal("Sy…"))
		Expect(commands[2].Rect).To(Equal(ui.Rect{X: 41, Y: 8, Width: 21, Height: 10}))
		Expect(commands[2].Clip).To(HaveValue(Equal(ui.Rect{X: 41.375, Y: 7.75, Width: 20.125, Height: 7.5})))

		limits.Max.Width = 4
		Expect(control.Layout(measure, limits)).To(Equal(limits.Max))
		commands = switchPaintCommands(control)
		Expect(commands).To(HaveLen(1), "a track narrower than its mark padding has no thumb or caption")
		Expect(commands[0].Rect).To(Equal(ui.Rect{X: 1, Y: 1, Width: 2, Height: 10}))
		Expect(commands[0].RoundedRect.Radius).To(Equal(float32(1)))
	})

	ginkgo.DescribeTable("omits all paint for an empty row", func(maxSize ui.Size) {
		_, err := newFileThemePaths(sizing, "", "").load(control)
		Expect(err).NotTo(HaveOccurred())
		Expect(control.Layout(measure, ui.Constraints{Max: maxSize})).To(Equal(maxSize))
		Expect(switchPaintCommands(control)).To(BeEmpty())
	}, ginkgo.Entry("zero width", ui.Size{Height: 8}), ginkgo.Entry("zero height", ui.Size{Width: 20}))

	ginkgo.DescribeTable("keeps explicit zero track dimensions instead of applying the fallback", func(css string, size ui.Size) {
		_, err := newFileThemePaths(sizing+css, "", "").load(control)
		Expect(err).NotTo(HaveOccurred())
		Expect(control.Layout(measure, limits)).To(Equal(size))
		commands := switchPaintCommands(control)
		Expect(commands).To(HaveLen(1))
		Expect(commands[0].Text).To(Equal("Sync files"))
	}, ginkgo.Entry("width", `.pill { width: 0; }`, ui.Size{Width: 75, Height: 24}),
		ginkgo.Entry("height", `.pill { height: 0; }`, ui.Size{Width: 107, Height: 24}))

	ginkgo.It("reads live palette and checked paint from one frame but waits for layout to resize", func() {
		base := sizing + `
			.pill { color: #777; background-color: #111; border-radius: 6px; }
			.pill::part(track) { background-color: #222; }
			.pill:checked::part(thumb) { background-color: #555; }
		`
		light := `.pill::part(top) { background-color: #333; }`
		dark := `
			.pill:checked { width: 48px; height: 18px; border-radius: 3px; color: #888;
				gradient: linear-gradient(to right, #aaa, #bbb); }
			.pill:checked::part(mark) { padding: 4px; background-color: #999; }
			.pill:checked::part(track) { background-color: #666; }
			.pill:checked::part(thumb) { background-color: transparent; }
		`
		theme, err := newFileThemePaths(base, light, dark).load(control)
		Expect(err).NotTo(HaveOccurred())
		Expect(control.Layout(measure, limits)).To(Equal(ui.Size{Width: 107, Height: 24}))
		unchecked := switchPaintCommands(control)
		Expect(unchecked).To(HaveLen(3))
		ink := func(n uint8) ui.Color { return ui.Color{R: n, G: n, B: n, A: 255} }
		Expect(unchecked[0].Gradient).To(Equal(ui.Gradient{From: ink(0x33), To: ink(0x22), Direction: ui.GradientToBottom}))
		Expect(unchecked[1].Color).To(Equal(ink(0x44)))

		state.SetChecked(true)
		checked := switchPaintCommands(control)
		Expect(checked).To(HaveLen(3))
		Expect(checked[0]).To(Equal(unchecked[0]))
		Expect(checked[1].Color).To(Equal(ink(0x55)))
		Expect(checked[1].Rect).To(Equal(ui.Rect{X: 21, Y: 7, Width: 10, Height: 10}))

		Expect(theme.SetDark(true)).To(Succeed())
		live := switchPaintCommands(control)
		Expect(live).To(HaveLen(3), "an explicit transparent thumb overrides the mark")
		Expect(live[0].Rect).To(Equal(checked[0].Rect))
		Expect(live[0].RoundedRect.Radius).To(Equal(float32(6)))
		Expect(live[0].Color).To(Equal(ink(0x66)))
		Expect(live[1].Gradient).To(Equal(ui.Gradient{From: ink(0xaa), To: ink(0xbb), Direction: ui.GradientToRight}))
		Expect(live[2].Rect).To(Equal(checked[2].Rect))
		Expect(live[2].Color).To(Equal(ink(0x88)))

		Expect(control.Layout(measure, limits)).To(Equal(ui.Size{Width: 123, Height: 24}))
		resized := switchPaintCommands(control)
		Expect(resized[0].Rect).To(Equal(ui.Rect{X: 1, Y: 3, Width: 48, Height: 18}))
		Expect(resized[0].RoundedRect.Radius).To(Equal(float32(3)))
		Expect(theme.SetDark(false)).To(Succeed())
		Expect(switchPaintCommands(control)[1].Rect).To(Equal(ui.Rect{X: 35, Y: 7, Width: 10, Height: 10}))
	})

	ginkgo.It("changes decorative colors without moving their bounds or changing the last interaction", func() {
		light := `.pill:focus { border-width: 1px; border-color: #111; }
			.pill:focus::part(glow) { height: 3px; background-color: #222; }`
		dark := `.pill:focus { border-width: 2px; border-color: #333; }
			.pill:focus::part(glow) { height: 5px; background-color: #444; }`
		theme, err := newFileThemePaths(sizing, light, dark).load(control)
		Expect(err).NotTo(HaveOccurred())
		control.SetStateMetadata(ui.StateMetadata{Focus: true})
		Expect(control.Layout(measure, limits)).Error().NotTo(HaveOccurred())
		want := switchPaintCommands(control)
		Expect(want).To(HaveLen(5))
		Expect(want[0].Shadow.Blur).To(Equal(float32(3)))
		Expect(want[2].Rect.Width).To(Equal(float32(30)))

		control.SetStateMetadata(ui.StateMetadata{})
		Expect(theme.SetDark(true)).To(Succeed())
		want[0].Color = ui.Color{R: 0x44, G: 0x44, B: 0x44, A: 255}
		want[1].Color = ui.Color{R: 0x33, G: 0x33, B: 0x33, A: 255}
		Expect(switchPaintCommands(control)).To(Equal(want))
		Expect(control.Layout(measure, limits)).Error().NotTo(HaveOccurred())
		Expect(switchPaintCommands(control)).To(HaveLen(3))
	})

	ginkgo.It("keeps valid paint after an invalid reload or a failed fitting probe", func() {
		paths := newFileThemePaths(sizing, "", "")
		theme, err := paths.load(control)
		Expect(err).NotTo(HaveOccurred())
		Expect(control.Layout(measure, limits)).Error().NotTo(HaveOccurred())
		want := switchPaintCommands(control)
		writeThemeCSS(paths.dark, `.pill { width: 140px; height: 140px; }`)
		Expect(theme.Reload()).To(MatchError(ContainSubstring("rounded rectangle radius must be between 0 and 64")))
		Expect(theme.SetDark(true)).To(Succeed())
		Expect(switchPaintCommands(control)).To(Equal(want))

		measureText := measure.Measure
		measure.Measure = func(text, font string, size float32) (ui.Size, error) {
			if strings.Contains(text, "…") {
				return ui.Size{}, errors.New("probe failed")
			}
			return measureText(text, font, size)
		}
		limits.Max.Width = 59
		Expect(control.Layout(measure, limits)).Error().To(MatchError(ContainSubstring("probe failed")))
		Expect(switchPaintCommands(control)).To(Equal(want))
	})

	ginkgo.It("validates fitted radii and keeps earlier CSS paint on an unsupported runtime radius", func() {
		_, err := newFileThemePaths(`.pill { min-height: 1px; padding: 0; }`, "", "").load(control)
		Expect(err).NotTo(HaveOccurred())
		measure.Measure = func(string, string, float32) (ui.Size, error) { return ui.Size{Width: 12, Height: 140}, nil }
		Expect(control.Layout(measure, ui.Constraints{Max: ui.Size{Width: 80, Height: 150}})).Error().NotTo(HaveOccurred())
		want := switchPaintCommands(control)
		Expect(want).To(HaveLen(2))
		Expect(want[0].RoundedRect.Radius).To(Equal(float32(40)))
		Expect(want[1].RoundedRect.Radius).To(Equal(float32(40)))
		Expect(control.Layout(measure, limits)).Error().To(MatchError(ContainSubstring("rounded rectangle radius must be between 0 and 64")))
		Expect(switchPaintCommands(control)).To(Equal(want))
	})

	ginkgo.It("owns image payloads on oversized parts and restores the typed path until ordinary layout", func() {
		style := DefaultStyle()
		style.Background = &ui.NineTile{Path: "switch.png"}
		control = NewSwitch("notify", "Sync files", state, style, nil)
		_, err := newFileThemePaths(`switch { width: 150px; height: 140px; padding: 0; }`, "", "").load(control)
		Expect(err).NotTo(HaveOccurred())
		style.Background.Path = "caller-mutated.png"
		Expect(control.Layout(measure, limits)).Error().NotTo(HaveOccurred())
		commands := switchPaintCommands(control)
		Expect(commands[0].Type).To(Equal(ui.PaintNineTile))
		Expect(commands[0].Rect).To(Equal(ui.Rect{Width: 150, Height: 140}))
		Expect(commands[1].Type).To(Equal(ui.PaintNineTile))
		Expect(commands[1].Rect).To(Equal(ui.Rect{Width: 140, Height: 140}))
		commands[0].NineTile.Path = "command-mutated.png"
		Expect(commands[1].NineTile.Path).To(Equal("switch.png"))
		Expect(switchPaintCommands(control)[0].NineTile.Path).To(Equal("switch.png"))

		typed := NewSwitch("typed", "Sync files", state, DefaultStyle(), nil)
		Expect(typed.Layout(measure, limits)).Error().NotTo(HaveOccurred())
		Expect(control.LayoutResolved(measure, limits, DefaultStyle())).Error().NotTo(HaveOccurred())
		want := switchPaintCommands(typed)
		Expect(switchPaintCommands(control)).To(Equal(want))
		badMeasure := &ui.LayoutContext{Measure: func(string, string, float32) (ui.Size, error) {
			return ui.Size{}, errors.New("measure failed")
		}}
		Expect(control.Layout(badMeasure, limits)).Error().To(MatchError(ContainSubstring("measure failed")))
		Expect(switchPaintCommands(control)).To(Equal(want))
		Expect(control.Layout(measure, limits)).Error().NotTo(HaveOccurred())
		Expect(switchPaintCommands(control)[0].NineTile.Path).To(Equal("switch.png"))
	})
})
