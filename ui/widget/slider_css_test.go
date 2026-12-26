package widget

import (
	"math"
	"slices"

	"github.com/metalgrid/weld/ui"
	ginkgo "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

var _ = ginkgo.Describe("File-themed Slider surfaces", func() {
	room := ui.Constraints{Max: ui.Size{Width: 250, Height: 100}}

	ginkgo.It("shares constrained thumb-center geometry between paint and routed input", func() {
		state := NewSliderState()
		state.SetValue(50)
		var changes []float32
		slider := NewSlider("level", state, 0, 100, 5, DefaultStyle(), func(v float32) { changes = append(changes, v) })
		paths := newFileThemePaths(`
			slider { width: 120px; height: 40px; padding: 4px; margin: 3px 5px 7px 11px;
				shadow: 2px 3px 4px 5px #12345678; }
			slider::part(track) { height: 8px; padding: 2px; }
			slider::part(range) { background-color: #abc; }
			slider::part(thumb) { width: 14px; height: 18px; }
		`, "", "")
		_, err := paths.load(slider)
		Expect(err).NotTo(HaveOccurred())
		Expect(slider.Layout(nil, room)).To(Equal(ui.Size{Width: 154, Height: 68}))
		// The content starts at (18, 9) after the margin and outward shadow.
		Expect(hostPaintCommands(slider)).To(ContainElements(
			And(HaveField("Type", ui.PaintShadow), HaveField("Rect", ui.Rect{X: 29, Y: 25, Width: 98, Height: 8})),
			And(HaveField("Type", ui.PaintRoundedRect), HaveField("Rect", ui.Rect{X: 31, Y: 27, Width: 47, Height: 4})),
			And(HaveField("Type", ui.PaintRect), HaveField("Rect", ui.Rect{X: 71, Y: 20, Width: 14, Height: 18})),
		))

		var router ui.Router
		Expect(router.Register(slider)).To(Succeed())
		for _, key := range []struct {
			name ui.Key
			want float32
		}{{"End", 100}, {"ArrowLeft", 95}, {"Home", 0}} {
			Expect(router.Route(ui.Event{Type: ui.EventKeyDown, Target: slider.ID(), Key: key.name})).To(BeTrue())
			Expect(state.Value()).To(Equal(key.want))
		}
		for _, move := range []struct {
			kind    ui.EventType
			x, want float32
		}{{ui.EventPointerDown, 29, 0}, {ui.EventPointerMove, 78, 50}, {ui.EventPointerMove, 127, 100}, {ui.EventPointerUp, 127, 100}} {
			Expect(router.Route(ui.Event{Type: move.kind, Target: slider.ID(), Pointer: ui.Point{X: move.x, Y: 29}})).To(BeTrue())
			Expect(state.Value()).To(Equal(move.want))
		}

		// With room for only the constrained thumb, the zero-width track has no fill.
		tight := ui.Constraints{Max: ui.Size{Width: 52, Height: 68}}
		Expect(slider.Layout(nil, tight)).To(Equal(tight.Max))
		Expect(hostPaintCommands(slider)).To(ConsistOf(
			And(HaveField("Type", ui.PaintShadow), HaveField("Rect", ui.Rect{X: 22, Y: 20, Width: 10, Height: 18})),
			And(HaveField("Type", ui.PaintRect), HaveField("Rect", ui.Rect{X: 22, Y: 20, Width: 10, Height: 18})),
		))
		Expect(router.Route(ui.Event{Type: ui.EventPointerDown, Target: slider.ID(), Pointer: ui.Point{X: 27, Y: 29}})).To(BeTrue())
		Expect(state.Value()).To(Equal(float32(0)))
		router.CancelPointer()
		Expect(router.Route(ui.Event{Type: ui.EventPointerMove, Target: slider.ID(), Pointer: ui.Point{X: 30, Y: 29}})).To(BeFalse())
		Expect(changes).To(Equal([]float32{100, 95, 0, 50, 100, 0}))
	})

	ginkgo.DescribeTable("keeps sizing-only CSS Slider geometry inside the cell",
		func(css string, width float32, want []ui.PaintCommand) {
			slider := NewSlider("level", NewSliderState(), 0, 100, 1, DefaultStyle(), nil)
			paths := newFileThemePaths(css, "", "")
			_, err := paths.load(slider)
			Expect(err).NotTo(HaveOccurred())
			Expect(slider.Layout(nil, room)).To(Equal(ui.Size{Width: width, Height: 6}))
			Expect(hostPaintCommands(slider)).To(Equal(want))
		},
		ginkgo.Entry("default padding gives way to a nonzero thumb", `slider { width: 12px; height: 6px; }`, float32(12),
			[]ui.PaintCommand{{Rect: ui.Rect{Width: 12, Height: 6}, Color: DefaultStyle().SelectionColor}}),
		ginkgo.Entry("the fallback centers a smaller thumb", `slider { width: 12px; height: 6px; } slider::part(thumb) { width: 4px; }`, float32(12),
			[]ui.PaintCommand{{Rect: ui.Rect{X: 4, Width: 4, Height: 6}, Color: DefaultStyle().SelectionColor}}),
		ginkgo.Entry("explicit padding can use the entire width", `slider { width: 12px; height: 6px; padding: 8px; }`, float32(12), []ui.PaintCommand(nil)),
		ginkgo.Entry("an explicit zero host width stays empty", `slider { width: 0; height: 6px; }`, float32(0), []ui.PaintCommand(nil)),
		ginkgo.Entry("an explicit zero thumb width stays empty", `slider { width: 12px; height: 6px; } slider::part(thumb) { width: 0; }`,
			float32(12), []ui.PaintCommand(nil)),
	)

	ginkgo.It("keeps named layers and typed shadows inside the inherited viewport", func() {
		state := NewSliderState()
		state.SetValue(50)
		slider := NewSlider("level", state, 0, 100, 1, DefaultStyle(), nil)
		paths := newFileThemePaths(`
			slider { width: 100px; height: 40px; padding: 0; shadow: 0 0 2px 0 #12345678; }
			slider::part(track) { height: 6px; padding: 1px; border-radius: 3px; background-color: #123; }
			slider::part(track-top) { background-color: #456; }
			slider::part(track-highlight) { background-color: #789; height: 2px; }
			slider::part(track-shadow) { background-color: #abc; height: 4px; width: 2px; margin-top: 1px; }
			slider::part(track-glow) { background-color: #def; height: 20px; width: 3px; }
			slider::part(range) { color: #010203; background-color: #040506; }
			slider::part(thumb) { width: 12px; height: 14px; border-radius: 6px; background-color: #102030; }
			slider::part(thumb-top) { background-color: #405060; }
			slider::part(thumb-highlight) { background-color: #708090; height: 2px; }
			slider::part(thumb-shadow) { background-color: #90a0b0; height: 3px; }
			slider::part(thumb-glow) { background-color: #b0c0d0; height: 5px; }
		`, "", "")
		_, err := paths.load(slider)
		Expect(err).NotTo(HaveOccurred())
		Expect(slider.Layout(nil, room)).To(Equal(ui.Size{Width: 104, Height: 44}))
		shadows := func(cmds []ui.PaintCommand) []ui.PaintCommand {
			return slices.DeleteFunc(cmds, func(cmd ui.PaintCommand) bool { return cmd.Type != ui.PaintShadow })
		}
		Expect(shadows(hostPaintCommands(slider))).To(HaveLen(7)) // Three typed, four named.

		viewport := ui.Rect{X: 20.375, Y: 22.75, Width: 90, Height: 40}
		root := ui.NewPaintContext(ui.Point{})
		root.SetClip(viewport)
		child := root.Child(ui.Point{X: 11.375, Y: 20.75})
		slider.Paint(child)
		Expect(child.Commands()).To(HaveEach(HaveField("Clip", new(viewport))))
		kept := shadows(child.Commands())
		Expect(kept).To(HaveLen(3))
		Expect(kept).To(HaveEach(HaveField("Rect", ui.Rect{X: 57.375, Y: 35.75, Width: 12, Height: 14})))
		Expect(child.Commands()).To(ContainElements(
			And(HaveField("Type", ui.PaintGradient), HaveField("Rect", ui.Rect{X: 20.375, Y: 40.75, Width: 43, Height: 4})),
			HaveField("Color", ui.Color{R: 0x77, G: 0x88, B: 0x99, A: 255}),
			HaveField("Color", ui.Color{R: 0x70, G: 0x80, B: 0x90, A: 255}),
		))
	})

	ginkgo.It("retains successful paint after failure and resets to owned typed paint", func() {
		state := NewSliderState()
		state.SetValue(50)
		slider := NewSlider("level", state, 0, 100, 1, DefaultStyle(), nil)
		paths := newFileThemePaths(`
			slider { width: 100px; height: 40px; padding: 0; }
			slider::part(track) { height: 6px; background-color: #123; }
			slider::part(range) { color: transparent; background-color: #456; }
			slider::part(thumb) { width: 12px; height: 14px; background-color: transparent; }
		`, "", `slider { width: 80px; }`)
		theme, err := paths.load(slider)
		Expect(err).NotTo(HaveOccurred())
		Expect(slider.Layout(nil, room)).To(Equal(ui.Size{Width: 100, Height: 40}))
		before := hostPaintCommands(slider)
		Expect(before).To(HaveLen(2)) // No thumb fill, despite its opaque typed default.
		Expect(before[1].Gradient).To(Equal(ui.Gradient{To: ui.Color{R: 0x44, G: 0x55, B: 0x66, A: 255}, Direction: ui.GradientToBottom}))

		writeThemeCSS(paths.dark, `slider::part(thumb) { width: bogus; }`)
		Expect(theme.Reload()).To(MatchError(ContainSubstring(`property "width"`)))
		Expect(slider.Layout(nil, room)).To(Equal(ui.Size{Width: 100, Height: 40}))
		Expect(hostPaintCommands(slider)).To(Equal(before))
		Expect(theme.SetDark(true)).To(Succeed())
		invalid := room
		invalid.Max.Width = float32(math.NaN())
		Expect(slider.Layout(nil, invalid)).Error().To(MatchError(ContainSubstring("layout size must be finite")))
		Expect(hostPaintCommands(slider)).To(Equal(before))

		typed := DefaultStyle()
		typed.Background = new(ui.NineTile{Path: "typed.png"})
		Expect(slider.LayoutResolved(nil, room, typed)).To(Equal(ui.Size{Width: 160, Height: 32}))
		typed.Background.Path = "changed.png"
		Expect(hostPaintCommands(slider)).To(HaveLen(3))
		Expect(hostPaintCommands(slider)).To(HaveEach(And(HaveField("Type", ui.PaintNineTile), HaveField("NineTile.Path", "typed.png"))))
		Expect(slider.Layout(nil, room)).To(Equal(ui.Size{Width: 80, Height: 40}))
		Expect(theme.SetDark(false)).To(Succeed())
		Expect(slider.Layout(nil, room)).To(Equal(ui.Size{Width: 100, Height: 40}))
		Expect(hostPaintCommands(slider)).To(Equal(before))
	})
})
